package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/config"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/service"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestLoginReturnsOnlyAfterSessionPersistence(t *testing.T) {
	t.Run("blocked persistence delays success and publishes a usable token", func(t *testing.T) {
		app, db := loginPersistenceFixture(t)
		lock := holdLoginWriteLock(t, db)

		responses := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			responses <- performLogin(app, context.Background())
		}()

		select {
		case early := <-responses:
			releaseLoginWriteLock(t, lock)
			t.Fatalf("login returned status %d while the session INSERT was still blocked", early.Code)
		case <-time.After(150 * time.Millisecond):
		}

		releaseLoginWriteLock(t, lock)
		login := awaitLoginResponse(t, responses)
		if login.Code != http.StatusOK {
			t.Fatalf("login after session persistence returned %d: %s", login.Code, login.Body.String())
		}
		token := loginToken(t, login)
		for attempt := 1; attempt <= 2; attempt++ {
			assets := performAssetRequest(app, token)
			if assets.Code != http.StatusOK {
				t.Fatalf("protected asset request %d returned %d immediately after login: %s", attempt, assets.Code, assets.Body.String())
			}
		}
	})

	t.Run("cancellation publishes no session and a later login can retry", func(t *testing.T) {
		app, db := loginPersistenceFixture(t)
		lock := holdLoginWriteLock(t, db)
		ctx, cancel := context.WithCancel(context.Background())
		responses := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			responses <- performLogin(app, ctx)
		}()

		select {
		case early := <-responses:
			cancel()
			releaseLoginWriteLock(t, lock)
			t.Fatalf("cancelable login returned status %d before the blocked session write completed", early.Code)
		case <-time.After(150 * time.Millisecond):
		}
		cancel()
		releaseLoginWriteLock(t, lock)
		cancelled := awaitLoginResponse(t, responses)
		if cancelled.Code == http.StatusOK {
			t.Fatalf("canceled login returned a successful token: %s", cancelled.Body.String())
		}
		var sessions int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&sessions); err != nil {
			t.Fatal(err)
		}
		if sessions != 0 {
			t.Fatalf("canceled login persisted %d session records", sessions)
		}

		retry := performLogin(app, context.Background())
		if retry.Code != http.StatusOK {
			t.Fatalf("login could not retry after cancellation: status=%d body=%s", retry.Code, retry.Body.String())
		}
		assets := performAssetRequest(app, loginToken(t, retry))
		if assets.Code != http.StatusOK {
			t.Fatalf("first protected request after retry returned %d: %s", assets.Code, assets.Body.String())
		}
	})
}

func loginPersistenceFixture(t *testing.T) (*App, *sql.DB) {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "login-persistence.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := storage.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('org-login','Yangquan Login Operations',?)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES('analyst-login','org-login','analyst@yangquan.test',?,'analyst',1,?)`, service.PasswordHash("correct horse"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO data_assets(id,organization_id,name,classification,state,row_count,version,created_at,updated_at,retention_days) VALUES('asset-login','org-login','Vehicle Events','internal','published',5,1,?,?,365)`, now, now); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(db, config.Config{SessionTTL: time.Hour}, logger), db
}

func holdLoginWriteLock(t *testing.T, db *sql.DB) *sql.Conn {
	t.Helper()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), `BEGIN IMMEDIATE`); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	return conn
}

func releaseLoginWriteLock(t *testing.T, conn *sql.Conn) {
	t.Helper()
	if _, err := conn.ExecContext(context.Background(), `ROLLBACK`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
}

func performLogin(app *App, ctx context.Context) *httptest.ResponseRecorder {
	body := bytes.NewBufferString(`{"Email":"analyst@yangquan.test","Password":"correct horse"}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", body).WithContext(ctx)
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)
	return recorder
}

func awaitLoginResponse(t *testing.T, responses <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case response := <-responses:
		return response
	case <-time.After(3 * time.Second):
		t.Fatal("login did not return after the persistence boundary was released")
		return nil
	}
}

func loginToken(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Token == "" {
		t.Fatalf("login response contained no token: %s", response.Body.String())
	}
	return payload.Token
}

func performAssetRequest(app *App, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/v1/assets", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, req)
	return recorder
}

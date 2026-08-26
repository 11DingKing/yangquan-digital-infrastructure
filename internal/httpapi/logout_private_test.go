package httpapi_test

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
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/httpapi"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/service"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestLogoutDoesNotAcknowledgeBeforeRevocation(t *testing.T) {
	databasePath := filepath.Join(t.TempDir(), "logout.db")
	db, err := storage.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := storage.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('org-1','Operations',?)`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES('operator-1','org-1','operator@example.com',?,'operator',1,?)`, service.PasswordHash("secret"), now); err != nil {
		t.Fatal(err)
	}

	app := httpapi.New(db, config.Config{SessionTTL: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(app.Handler())
	t.Cleanup(server.Close)

	loginBody := bytes.NewBufferString(`{"Email":"operator@example.com","Password":"secret"}`)
	loginResponse, err := http.Post(server.URL+"/v1/auth/login", "application/json", loginBody)
	if err != nil {
		t.Fatal(err)
	}
	defer loginResponse.Body.Close()
	if loginResponse.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", loginResponse.StatusCode)
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(loginResponse.Body).Decode(&login); err != nil {
		t.Fatal(err)
	}
	if login.Token == "" {
		t.Fatal("login returned an empty token")
	}

	assetsRequest, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/assets", nil)
	assetsRequest.Header.Set("Authorization", "Bearer "+login.Token)
	assetsResponse, err := http.DefaultClient.Do(assetsRequest)
	if err != nil {
		t.Fatal(err)
	}
	_ = assetsResponse.Body.Close()
	if assetsResponse.StatusCode != http.StatusOK {
		t.Fatalf("protected asset request before logout = %d, want 200", assetsResponse.StatusCode)
	}

	lockDB, err := storage.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lockDB.Close() })
	lockTx, err := lockDB.BeginTx(context.Background(), &sql.TxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	lockReleased := false
	t.Cleanup(func() {
		if !lockReleased {
			_ = lockTx.Rollback()
		}
	})
	if _, err := lockTx.Exec(`UPDATE organizations SET name=name WHERE id='org-1'`); err != nil {
		t.Fatal(err)
	}

	logoutContext, cancelLogout := context.WithCancel(context.Background())
	defer cancelLogout()
	logoutRequest, _ := http.NewRequestWithContext(logoutContext, http.MethodPost, server.URL+"/v1/auth/logout", nil)
	logoutRequest.Header.Set("Authorization", "Bearer "+login.Token)
	type result struct {
		status int
		err    error
	}
	logoutDone := make(chan result, 1)
	go func() {
		response, requestErr := http.DefaultClient.Do(logoutRequest)
		if requestErr != nil {
			logoutDone <- result{err: requestErr}
			return
		}
		_ = response.Body.Close()
		logoutDone <- result{status: response.StatusCode}
	}()

	select {
	case got := <-logoutDone:
		if got.err == nil && got.status == http.StatusNoContent {
			t.Fatal("logout returned 204 while the session revocation was blocked")
		}
		t.Fatalf("logout ended before revocation could complete: status=%d err=%v", got.status, got.err)
	case <-time.After(300 * time.Millisecond):
	}

	cancelLogout()
	select {
	case got := <-logoutDone:
		if got.err == nil && got.status == http.StatusNoContent {
			t.Fatal("canceled logout was reported as successful")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled logout did not return")
	}

	var revokedAt sql.NullString
	if err := db.QueryRow(`SELECT revoked_at FROM sessions WHERE token_hash=?`, service.PasswordHash(login.Token)).Scan(&revokedAt); err != nil {
		t.Fatal(err)
	}
	if revokedAt.Valid {
		t.Fatalf("canceled logout unexpectedly revoked the session at %s", revokedAt.String)
	}
	if err := lockTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	lockReleased = true

	retryRequest, _ := http.NewRequest(http.MethodPost, server.URL+"/v1/auth/logout", nil)
	retryRequest.Header.Set("Authorization", "Bearer "+login.Token)
	retryResponse, err := http.DefaultClient.Do(retryRequest)
	if err != nil {
		t.Fatal(err)
	}
	_ = retryResponse.Body.Close()
	if retryResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("retried logout status = %d, want 204", retryResponse.StatusCode)
	}

	replayRequest, _ := http.NewRequest(http.MethodGet, server.URL+"/v1/assets", nil)
	replayRequest.Header.Set("Authorization", "Bearer "+login.Token)
	replayResponse, err := http.DefaultClient.Do(replayRequest)
	if err != nil {
		t.Fatal(err)
	}
	_ = replayResponse.Body.Close()
	if replayResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token after successful logout returned %d, want 401", replayResponse.StatusCode)
	}
}

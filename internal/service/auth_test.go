package service

import (
	"context"
	"errors"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func authFixture(t *testing.T) (context.Context, repository.Sessions, repository.Users) {
	t.Helper()
	db, e := storage.Open(filepath.Join(t.TempDir(), "auth.db"))
	if e != nil {
		t.Fatal(e)
	}
	if e = storage.Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	if _, e = db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('o','Org',?)`, now.Format(time.RFC3339)); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES('u','o','operator@yangquan',?,'operator',1,?)`, PasswordHash("pw"), now.Format(time.RFC3339)); e != nil {
		t.Fatal(e)
	}
	return context.Background(), repository.Sessions{DB: db}, repository.Users{DB: db}
}

// The completion semantics the operator portal relies on: success is reported
// only once the revocation is actually committed, the token is immediately
// invalid, an interrupted revoke reports failure (so it never lies about
// success), and a retry after recovery is safe.
func TestLogoutCompletionSemantics(t *testing.T) {
	ctx, sessions, users := authFixture(t)

	u, e := users.FindByEmail(ctx, "operator@yangquan")
	if e != nil {
		t.Fatal(e)
	}
	auth := Auth{Users: users, Sessions: sessions, TTL: time.Hour}
	_, s, e := auth.Login(ctx, u.Email, "pw")
	if e != nil {
		t.Fatal(e)
	}

	// Logout returns synchronously and reports success only on committed revoke.
	if e := auth.Logout(ctx, s); e != nil {
		t.Fatalf("logout: %v", e)
	}
	// Immediately after logout the old credential must be unusable.
	got, e := sessions.Find(ctx, hash(s.TokenHash))
	if e != nil || got.RevokedAt == nil {
		t.Fatalf("old credential still valid after logout: %+v %v", got, e)
	}

	// An interrupted logout must surface its error rather than return nil.
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if e := auth.Logout(cancelled, s); e == nil {
		t.Fatal("cancelled logout reported success without a real revoke")
	}
	// After the failed attempt the session is still revoked (from before), so a
	// recovery retry is safe and idempotent.
	if e := auth.Logout(context.Background(), s); e != nil {
		t.Fatalf("retry after interruption: %v", e)
	}

	// A missing session must never be a silent success.
	if e := auth.Logout(context.Background(), domain.Session{ID: "ghost"}); !errors.Is(e, domain.ErrNotFound) {
		t.Fatalf("missing session logout want ErrNotFound, got %v", e)
	}
}

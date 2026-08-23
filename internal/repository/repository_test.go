package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	db, e := storage.Open(filepath.Join(t.TempDir(), "repo.db"))
	if e != nil {
		t.Fatal(e)
	}
	if e = storage.Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('o','Org',?)`, time.Now().UTC().Format(time.RFC3339))
	if e != nil {
		t.Fatal(e)
	}
	return context.Background(), db
}
func TestUsersAndSessions(t *testing.T) {
	ctx, db := fixture(t)
	defer db.Close()
	u := domain.User{ID: "u", OrganizationID: "o", Email: "operator@yangquan", PasswordHash: "pw", Role: domain.RoleOperator, Active: true, CreatedAt: time.Now()}
	if e := (Users{db}).Create(ctx, u); e != nil {
		t.Fatal(e)
	}
	got, e := (Users{db}).FindByEmail(ctx, u.Email)
	if e != nil || got.ID != u.ID {
		t.Fatal(got, e)
	}
	s := domain.Session{ID: "s", UserID: "u", TokenHash: "h", ExpiresAt: ptrTime(time.Now().Add(time.Hour))}
	if e = (Sessions{db}).Save(ctx, s); e != nil {
		t.Fatal(e)
	}
	if _, e = (Sessions{db}).Find(ctx, "h"); e != nil {
		t.Fatal(e)
	}
}
func TestSessionRevokeSemantics(t *testing.T) {
	ctx, db := fixture(t)
	defer db.Close()
	if e := (Users{db}).Create(ctx, domain.User{ID: "u", OrganizationID: "o", Email: "operator@yangquan", PasswordHash: "pw", Role: domain.RoleOperator, Active: true, CreatedAt: time.Now()}); e != nil {
		t.Fatal(e)
	}
	sess := domain.Session{ID: "s", UserID: "u", TokenHash: "h", ExpiresAt: ptrTime(time.Now().Add(time.Hour))}
	if e := (Sessions{db}).Save(ctx, sess); e != nil {
		t.Fatal(e)
	}
	// Revocation must succeed synchronously and the token must be unusable.
	if e := (Sessions{db}).Revoke(ctx, sess.ID); e != nil {
		t.Fatalf("revoke: %v", e)
	}
	got, e := (Sessions{db}).Find(ctx, "h")
	if e != nil || got.RevokedAt == nil {
		t.Fatalf("revoked session still usable: %+v %v", got, e)
	}
	// Retrying on an already-revoked session is idempotent: the credential
	// remains invalid, so a client recovering from a network blip may safely retry.
	if e := (Sessions{db}).Revoke(ctx, sess.ID); e != nil {
		t.Fatalf("idempotent revoke: %v", e)
	}
	// A missing session must surface not-found, never a silent success.
	if e := (Sessions{db}).Revoke(ctx, "nope"); !errors.Is(e, domain.ErrNotFound) {
		t.Fatalf("missing session revoke want ErrNotFound, got %v", e)
	}
}
func ptrTime(t time.Time) *time.Time { return &t }
func TestAssetVersionConflict(t *testing.T) {
	ctx, db := fixture(t)
	defer db.Close()
	a := domain.Asset{ID: "a", OrganizationID: "o", Name: "road", Classification: "public", State: domain.AssetDraft, RowCount: 4, Version: 1, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	r := Assets{db}
	if e := r.Create(ctx, a); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Move(ctx, "a", domain.AssetDraft, domain.AssetPublished, 1); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Move(ctx, "a", domain.AssetPublished, domain.AssetRevoked, 1); e != domain.ErrConflict {
		t.Fatal(e)
	}
}

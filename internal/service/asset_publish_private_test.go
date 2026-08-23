package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestAssetPublishRollsBackWhenAuditWriteFails(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(filepath.Join(t.TempDir(), "asset-publish.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = storage.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err = db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('org-asset','Asset Org',?)`, now); err != nil {
		t.Fatal(err)
	}
	assetRepo := repository.Assets{DB: db}
	asset := domain.Asset{ID: "asset-draft", OrganizationID: "org-asset", Name: "traffic-feed", Classification: "public", State: domain.AssetDraft, RowCount: 42, Version: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err = assetRepo.Create(ctx, asset); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TRIGGER reject_asset_publish_audit BEFORE INSERT ON audit_events WHEN NEW.object_type='data_asset' AND NEW.action='publish' BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	svc := Assets{Repo: assetRepo, Audit: repository.Audit{DB: db}}
	if _, err = svc.Publish(ctx, asset.ID); err == nil {
		t.Fatal("publish unexpectedly succeeded while audit writes were rejected")
	}
	got, err := assetRepo.Get(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != domain.AssetDraft || got.Version != 1 {
		t.Fatalf("failed publish changed asset: state=%s version=%d", got.State, got.Version)
	}
	var events int
	if err = db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE object_type='data_asset' AND object_id=? AND action='publish'`, asset.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 0 {
		t.Fatalf("failed publish left audit events: %d", events)
	}
	if _, err = db.Exec(`DROP TRIGGER reject_asset_publish_audit`); err != nil {
		t.Fatal(err)
	}
	published, err := svc.Publish(ctx, asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if published.State != domain.AssetPublished || published.Version != 2 {
		t.Fatalf("retry did not publish asset: state=%s version=%d", published.State, published.Version)
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE object_type='data_asset' AND object_id=? AND action='publish' AND result='accepted'`, asset.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 1 {
		t.Fatalf("successful publish audit count=%d", events)
	}
}

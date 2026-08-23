package service

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func serviceFixture(t *testing.T) (context.Context, *sql.DB, domain.Asset, domain.ComputePool) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "svc.db"))
	if e != nil {
		t.Fatal(e)
	}
	if e = storage.Migrate(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES('o','Org',?)`, now.Format(time.RFC3339))
	db.Exec(`INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES('u','o','u@org','pw','operator',1,?)`, now.Format(time.RFC3339))
	a := domain.Asset{ID: "a", OrganizationID: "o", Name: "road", Classification: "public", State: domain.AssetPublished, RowCount: 10, Version: 1, CreatedAt: now, UpdatedAt: now}
	p := domain.ComputePool{ID: "p", OrganizationID: "o", Name: "pool", Capacity: 100, State: domain.PoolReady, Version: 1, CreatedAt: now}
	if e = (repository.Assets{DB: db}).Create(context.Background(), a); e != nil {
		t.Fatal(e)
	}
	if e = (repository.Pools{DB: db}).Create(context.Background(), p); e != nil {
		t.Fatal(e)
	}
	return context.Background(), db, a, p
}
func TestPlanTransactionAndIdempotency(t *testing.T) {
	ctx, db, a, p := serviceFixture(t)
	defer db.Close()
	s := Jobs{DB: db, Assets: repository.Assets{DB: db}, Pools: repository.Pools{DB: db}, Jobs: repository.Jobs{DB: db}, Audit: repository.Audit{DB: db}, Outbox: repository.Outbox{DB: db}}
	j, e := s.Plan(ctx, "o", "u", a.ID, p.ID, "key-1", 20)
	if e != nil {
		t.Fatal(e)
	}
	same, e := s.Plan(ctx, "o", "u", a.ID, p.ID, "key-1", 20)
	if e != nil || same.ID != j.ID {
		t.Fatal(same, e)
	}
	var used int64
	if e = db.QueryRow(`SELECT used FROM compute_pools WHERE id='p'`).Scan(&used); e != nil || used != 20 {
		t.Fatal(used, e)
	}
}
func TestPlanRejectsDraft(t *testing.T) {
	ctx, db, a, p := serviceFixture(t)
	defer db.Close()
	a.State = domain.AssetDraft
	_, _ = (repository.Assets{DB: db}).Move(ctx, a.ID, domain.AssetPublished, domain.AssetDraft, 1)
	s := Jobs{DB: db, Assets: repository.Assets{DB: db}, Pools: repository.Pools{DB: db}, Jobs: repository.Jobs{DB: db}, Audit: repository.Audit{DB: db}, Outbox: repository.Outbox{DB: db}}
	if _, e := s.Plan(ctx, "o", "u", a.ID, p.ID, "key", 1); e == nil {
		t.Fatal("draft accepted")
	}
}

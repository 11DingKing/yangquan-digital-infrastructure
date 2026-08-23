package service

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestJobPlanRollsBackWhenAuditWriteFails(t *testing.T) {
	newFixture := func(t *testing.T) (context.Context, *sql.DB, domain.Asset, domain.ComputePool, Jobs) {
		t.Helper()
		ctx := context.Background()
		db, err := storage.Open(filepath.Join(t.TempDir(), "job-plan.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if err = storage.Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}

		now := time.Now().UTC()
		if _, err = db.ExecContext(ctx, `INSERT INTO organizations(id,name,created_at) VALUES('org-plan','Planning Org',?)`, now.Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(ctx, `INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES('operator-plan','org-plan','operator@planning.test','pw','operator',1,?)`, now.Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}

		asset := domain.Asset{ID: "asset-published", OrganizationID: "org-plan", Name: "Published road dataset", Classification: "public", State: domain.AssetPublished, RowCount: 500, Version: 1, CreatedAt: now, UpdatedAt: now}
		pool := domain.ComputePool{ID: "pool-ready", OrganizationID: "org-plan", Name: "Ready AI pool", Capacity: 100, State: domain.PoolReady, Version: 1, CreatedAt: now}
		if err = (repository.Assets{DB: db}).Create(ctx, asset); err != nil {
			t.Fatal(err)
		}
		if err = (repository.Pools{DB: db}).Create(ctx, pool); err != nil {
			t.Fatal(err)
		}

		jobs := Jobs{
			DB: db, Assets: repository.Assets{DB: db}, Pools: repository.Pools{DB: db},
			Jobs: repository.Jobs{DB: db}, Audit: repository.Audit{DB: db}, Outbox: repository.Outbox{DB: db},
		}
		return ctx, db, asset, pool, jobs
	}

	readInt := func(t *testing.T, db *sql.DB, query string) int64 {
		t.Helper()
		var value int64
		if err := db.QueryRow(query).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}

	t.Run("audit failure leaves no partial plan", func(t *testing.T) {
		ctx, db, asset, pool, jobs := newFixture(t)
		if _, err := db.ExecContext(ctx, `CREATE TRIGGER fail_job_plan_audit BEFORE INSERT ON audit_events WHEN NEW.object_type = 'ai_job' BEGIN SELECT RAISE(ABORT, 'forced audit failure'); END`); err != nil {
			t.Fatal(err)
		}

		if _, err := jobs.Plan(ctx, "org-plan", "operator-plan", asset.ID, pool.ID, "audit-failure-key", 20); err == nil {
			t.Fatal("expected job planning to report the audit failure")
		}
		if used := readInt(t, db, `SELECT used FROM compute_pools WHERE id='pool-ready'`); used != 0 {
			t.Errorf("failed plan retained %d units of compute capacity", used)
		}
		if count := readInt(t, db, `SELECT COUNT(*) FROM ai_jobs`); count != 0 {
			t.Errorf("failed plan left %d AI jobs", count)
		}
		if count := readInt(t, db, `SELECT COUNT(*) FROM outbox_messages`); count != 0 {
			t.Errorf("failed plan left %d dispatch events", count)
		}
		if count := readInt(t, db, `SELECT COUNT(*) FROM audit_events`); count != 0 {
			t.Errorf("failed plan left %d audit events", count)
		}
	})

	t.Run("successful plan remains idempotent", func(t *testing.T) {
		ctx, db, asset, pool, jobs := newFixture(t)
		created, err := jobs.Plan(ctx, "org-plan", "operator-plan", asset.ID, pool.ID, "successful-key", 20)
		if err != nil {
			t.Fatal(err)
		}
		retried, err := jobs.Plan(ctx, "org-plan", "operator-plan", asset.ID, pool.ID, "successful-key", 20)
		if err != nil {
			t.Fatal(err)
		}
		if retried.ID != created.ID {
			t.Fatalf("idempotent retry created job %q instead of returning %q", retried.ID, created.ID)
		}
		if used := readInt(t, db, `SELECT used FROM compute_pools WHERE id='pool-ready'`); used != 20 {
			t.Fatalf("successful idempotent plan used %d units, want 20", used)
		}
		for table, want := range map[string]int64{"ai_jobs": 1, "outbox_messages": 1, "audit_events": 1} {
			if count := readInt(t, db, `SELECT COUNT(*) FROM `+table); count != want {
				t.Errorf("successful idempotent plan left %d rows in %s, want %d", count, table, want)
			}
		}
	})
}

package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestCancelledJobPlanLeavesNoDurableSideEffects(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "cancelled-plan.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = storage.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	if _, err = db.Exec(`INSERT INTO organizations(id,name,created_at) VALUES(?,?,?)`, "cancel-org", "Cancellation Operations", now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?,?)`, "cancel-operator", "cancel-org", "operator@cancel.test", "hash", domain.RoleOperator, 1, now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	asset := domain.Asset{ID: "cancel-asset", OrganizationID: "cancel-org", Name: "Published road events", Classification: "public", State: domain.AssetPublished, RowCount: 25, Version: 1, CreatedAt: now, UpdatedAt: now}
	pool := domain.ComputePool{ID: "cancel-pool", OrganizationID: "cancel-org", Name: "Cancellation pool", Capacity: 100, State: domain.PoolReady, Version: 1, CreatedAt: now}
	assets := repository.Assets{DB: db}
	pools := repository.Pools{DB: db}
	jobs := repository.Jobs{DB: db}
	if err = assets.Create(context.Background(), asset); err != nil {
		t.Fatal(err)
	}
	if err = pools.Create(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	service := Jobs{DB: db, Assets: assets, Pools: pools, Jobs: jobs, Audit: repository.Audit{DB: db}, Outbox: repository.Outbox{DB: db}}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cancelledJob, err := service.Plan(cancelled, "cancel-org", "cancel-operator", asset.ID, pool.ID, "cancel-key", 20)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled plan error = %v, want context.Canceled", err)
	}

	var used int64
	var version, jobCount, outboxCount, auditCount int
	err = db.QueryRow(`SELECT used, version,
		(SELECT COUNT(*) FROM ai_jobs WHERE organization_id=? AND idempotency_key=?),
		(SELECT COUNT(*) FROM outbox_messages WHERE topic='job.dispatch'),
		(SELECT COUNT(*) FROM audit_events WHERE object_type='ai_job' AND action='plan')
		FROM compute_pools WHERE id=?`, "cancel-org", "cancel-key", pool.ID).Scan(&used, &version, &jobCount, &outboxCount, &auditCount)
	if err != nil {
		t.Fatal(err)
	}
	if used != 0 || version != 1 || jobCount != 0 || outboxCount != 0 || auditCount != 0 {
		t.Errorf("cancelled plan persisted side effects: used=%d version=%d jobs=%d outbox=%d audits=%d", used, version, jobCount, outboxCount, auditCount)
	}

	created, err := service.Plan(context.Background(), "cancel-org", "cancel-operator", asset.ID, pool.ID, "cancel-key", 20)
	if err != nil {
		t.Fatalf("valid retry failed: %v", err)
	}
	if cancelledJob.ID != "" && created.ID == cancelledJob.ID {
		t.Errorf("valid retry reused cancelled plan %s", created.ID)
	}
	if created.State != domain.JobReserved || created.RequestedUnits != 20 {
		t.Fatalf("valid retry created incomplete plan: state=%s units=%d", created.State, created.RequestedUnits)
	}
	repeated, err := service.Plan(context.Background(), "cancel-org", "cancel-operator", asset.ID, pool.ID, "cancel-key", 20)
	if err != nil || repeated.ID != created.ID {
		t.Fatalf("idempotent retry = (%s, %v), want job %s", repeated.ID, err, created.ID)
	}
	err = db.QueryRow(`SELECT used, version,
		(SELECT COUNT(*) FROM ai_jobs WHERE organization_id=? AND idempotency_key=?),
		(SELECT COUNT(*) FROM outbox_messages WHERE topic='job.dispatch' AND aggregate_id=?),
		(SELECT COUNT(*) FROM audit_events WHERE object_type='ai_job' AND object_id=? AND action='plan')
		FROM compute_pools WHERE id=?`, "cancel-org", "cancel-key", created.ID, created.ID, pool.ID).Scan(&used, &version, &jobCount, &outboxCount, &auditCount)
	if err != nil {
		t.Fatal(err)
	}
	if used != 20 || version != 2 || jobCount != 1 || outboxCount != 1 || auditCount != 1 {
		t.Fatalf("valid retries changed complete plan: used=%d version=%d jobs=%d outbox=%d audits=%d", used, version, jobCount, outboxCount, auditCount)
	}
}

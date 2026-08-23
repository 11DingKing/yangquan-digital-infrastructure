package service

import (
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
)

func TestJobCancelRollsBackWhenPoolReleaseFails(t *testing.T) {
	ctx, db, asset, pool := serviceFixture(t)
	defer db.Close()
	s := Jobs{DB: db, Assets: repository.Assets{DB: db}, Pools: repository.Pools{DB: db}, Jobs: repository.Jobs{DB: db}, Audit: repository.Audit{DB: db}, Outbox: repository.Outbox{DB: db}}
	job, err := s.Plan(ctx, "o", "u", asset.ID, pool.ID, "cancel-retry", 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `CREATE TRIGGER reject_pool_release BEFORE UPDATE OF used ON compute_pools WHEN NEW.used < OLD.used BEGIN SELECT RAISE(ABORT, 'release blocked'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Transition(ctx, job.ID, domain.JobCancelled, "operator stop"); err == nil {
		t.Fatal("cancel unexpectedly succeeded while release was blocked")
	}
	got, err := s.Jobs.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != domain.JobReserved || got.Version != job.Version {
		t.Fatalf("failed cancellation changed job: state=%s version=%d", got.State, got.Version)
	}
	var used int64
	if err = db.QueryRowContext(ctx, `SELECT used FROM compute_pools WHERE id=?`, pool.ID).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 20 {
		t.Fatalf("failed cancellation changed pool usage: %d", used)
	}
	if _, err = db.ExecContext(ctx, `DROP TRIGGER reject_pool_release`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Transition(ctx, job.ID, domain.JobCancelled, "operator stop"); err != nil {
		t.Fatal(err)
	}
	got, err = s.Jobs.Get(ctx, job.ID)
	if err != nil || got.State != domain.JobCancelled {
		t.Fatalf("retry did not cancel job: state=%s err=%v", got.State, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT used FROM compute_pools WHERE id=?`, pool.ID).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 0 {
		t.Fatalf("successful cancellation did not release pool: %d", used)
	}
	if _, err = s.Plan(ctx, "o", "u", asset.ID, pool.ID, "after-cancel", 100); err != nil {
		t.Fatalf("released capacity could not be reused: %v", err)
	}
}

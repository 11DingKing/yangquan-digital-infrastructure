package repository

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Jobs struct{ DB *sql.DB }

func (r Jobs) Get(ctx context.Context, id string) (domain.AIJob, error) {
	var j domain.AIJob
	var st, started, finished, created string
	e := r.DB.QueryRowContext(ctx, `SELECT id,organization_id,asset_id,pool_id,idempotency_key,state,requested_units,COALESCE(started_at,''),COALESCE(finished_at,''),error_message,version,created_at FROM ai_jobs WHERE id=?`, id).Scan(&j.ID, &j.OrganizationID, &j.AssetID, &j.PoolID, &j.IdempotencyKey, &st, &j.RequestedUnits, &started, &finished, &j.ErrorMessage, &j.Version, &created)
	if e == sql.ErrNoRows {
		return j, domain.ErrNotFound
	}
	if e != nil {
		return j, e
	}
	j.State = domain.JobState(st)
	j.CreatedAt, _ = time.Parse(time.RFC3339, created)
	if started != "" {
		v, _ := time.Parse(time.RFC3339, started)
		j.StartedAt = &v
	}
	if finished != "" {
		v, _ := time.Parse(time.RFC3339, finished)
		j.FinishedAt = &v
	}
	return j, nil
}
func (r Jobs) ByKey(ctx context.Context, org, key string) (domain.AIJob, error) {
	var id string
	e := r.DB.QueryRowContext(ctx, `SELECT id FROM ai_jobs WHERE organization_id=? AND idempotency_key=?`, org, key).Scan(&id)
	if e == sql.ErrNoRows {
		return domain.AIJob{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.AIJob{}, e
	}
	return r.Get(ctx, id)
}
func (r Jobs) CreateTx(ctx context.Context, tx *sql.Tx, j domain.AIJob) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO ai_jobs(id,organization_id,asset_id,pool_id,idempotency_key,state,requested_units,started_at,finished_at,error_message,version,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, j.ID, j.OrganizationID, j.AssetID, j.PoolID, j.IdempotencyKey, j.State, j.RequestedUnits, nil, nil, "", j.Version, j.CreatedAt.UTC().Format(time.RFC3339))
	return e
}
func (r Jobs) Move(ctx context.Context, id string, from, to domain.JobState, version int, errMsg string) (domain.AIJob, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	res, e := r.DB.ExecContext(ctx, `UPDATE ai_jobs SET state=?,version=version+1,error_message=?,started_at=CASE WHEN ?='running' THEN ? ELSE started_at END,finished_at=CASE WHEN ? IN ('succeeded','failed','cancelled') THEN ? ELSE finished_at END WHERE id=? AND state=? AND version=?`, to, errMsg, to, now, to, now, id, from, version)
	if e != nil {
		return domain.AIJob{}, e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.AIJob{}, domain.ErrConflict
	}
	return r.Get(ctx, id)
}
func (r Jobs) MoveCommitted(ctx context.Context, id string, from, to domain.JobState, version int, errMsg string) (domain.AIJob, error) {
	return r.Move(ctx, id, from, to, version, errMsg)
}

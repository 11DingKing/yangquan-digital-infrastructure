package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/google/uuid"
	"time"
)

type Jobs struct {
	DB     *sql.DB
	Assets repository.Assets
	Pools  repository.Pools
	Jobs   repository.Jobs
	Audit  repository.Audit
	Outbox repository.Outbox
}

func (s Jobs) Plan(ctx context.Context, org, actor, assetID, poolID, key string, units int64) (domain.AIJob, error) {
	if e := domain.ValidateUnits(units); e != nil {
		return domain.AIJob{}, e
	}
	if key == "" {
		return domain.AIJob{}, fmt.Errorf("%w: idempotency key", domain.ErrInvalid)
	}
	if old, e := s.Jobs.ByKey(ctx, org, key); e == nil {
		return old, nil
	}
	asset, e := s.Assets.Get(ctx, assetID)
	if e != nil {
		return domain.AIJob{}, e
	}
	if asset.OrganizationID != org || asset.State != domain.AssetPublished {
		return domain.AIJob{}, fmt.Errorf("%w: asset not publishable", domain.ErrConflict)
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return domain.AIJob{}, e
	}
	defer func() {
		if e != nil {
			_ = tx.Rollback()
		}
	}()
	if _, e = s.Pools.Reserve(ctx, tx, poolID, units); e != nil {
		return domain.AIJob{}, e
	}
	j := domain.AIJob{ID: uuid.NewString(), OrganizationID: org, AssetID: assetID, PoolID: poolID, IdempotencyKey: key, State: domain.JobReserved, RequestedUnits: units, Version: 1, CreatedAt: time.Now().UTC()}
	if e = s.Jobs.CreateTx(ctx, tx, j); e != nil {
		return domain.AIJob{}, e
	}
	payload, _ := json.Marshal(map[string]string{"job_id": j.ID})
	if e = s.Outbox.Enqueue(ctx, tx, "job.dispatch", j.ID, string(payload)); e != nil {
		return domain.AIJob{}, e
	}
	if e = s.Audit.Add(ctx, tx, actor, "ai_job", j.ID, "plan", "accepted", requestID(ctx)); e != nil {
		return domain.AIJob{}, e
	}
	if e = tx.Commit(); e != nil {
		return domain.AIJob{}, e
	}
	return j, nil
}
func (s Jobs) Transition(ctx context.Context, id string, to domain.JobState, msg string) (domain.AIJob, error) {
	j, e := s.Jobs.Get(ctx, id)
	if e != nil {
		return j, e
	}
	if !j.State.CanMove(to) {
		return j, fmt.Errorf("%w: job transition", domain.ErrConflict)
	}
	moved, e := s.Jobs.MoveCommitted(ctx, id, j.State, to, j.Version, msg)
	if e != nil {
		return domain.AIJob{}, e
	}
	if to == domain.JobFailed || to == domain.JobCancelled {
		if e = s.Pools.ReleaseCommitted(ctx, j.PoolID, j.RequestedUnits); e != nil {
			return domain.AIJob{}, e
		}
	}
	return moved, nil
}
func requestID(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey{}).(string); ok {
		return v
	}
	return "system"
}

type requestIDKey struct{}

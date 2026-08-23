package service

import (
	"context"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/google/uuid"
	"time"
)

type Pools struct{ Repo repository.Pools }

func (s Pools) Create(ctx context.Context, org, name string, capacity int64) (domain.ComputePool, error) {
	if e := domain.ValidateName(name); e != nil {
		return domain.ComputePool{}, e
	}
	if capacity <= 0 {
		return domain.ComputePool{}, fmt.Errorf("%w: capacity", domain.ErrInvalid)
	}
	p := domain.ComputePool{ID: uuid.NewString(), OrganizationID: org, Name: name, Capacity: capacity, State: domain.PoolReady, Version: 1, CreatedAt: time.Now().UTC()}
	return p, s.Repo.Create(ctx, p)
}
func (s Pools) Drain(ctx context.Context, id string) (domain.ComputePool, error) {
	p, e := s.Repo.Get(ctx, id)
	if e != nil {
		return p, e
	}
	if !p.State.CanMove(domain.PoolDraining) || p.Used > 0 {
		return p, fmt.Errorf("%w: pool in use", domain.ErrConflict)
	}
	return s.transition(ctx, id, p.State, domain.PoolDraining, p.Version)
}
func (s Pools) transition(ctx context.Context, id string, from, to domain.PoolState, version int) (domain.ComputePool, error) {
	_, e := s.Repo.DB.ExecContext(ctx, `UPDATE compute_pools SET state=?,version=version+1 WHERE id=? AND state=? AND version=?`, to, id, from, version)
	if e != nil {
		return domain.ComputePool{}, e
	}
	return s.Repo.Get(ctx, id)
}

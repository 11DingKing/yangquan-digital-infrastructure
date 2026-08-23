package service

import (
	"context"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/google/uuid"
	"time"
)

type Assets struct {
	Repo  repository.Assets
	Audit repository.Audit
}

func (s Assets) Create(ctx context.Context, org, name, class string, rows int64) (domain.Asset, error) {
	if e := domain.ValidateName(name); e != nil {
		return domain.Asset{}, e
	}
	if rows < 0 {
		return domain.Asset{}, fmt.Errorf("%w: row count", domain.ErrInvalid)
	}
	now := time.Now().UTC()
	a := domain.Asset{ID: uuid.NewString(), OrganizationID: org, Name: name, Classification: class, State: domain.AssetDraft, RowCount: rows, Version: 1, CreatedAt: now, UpdatedAt: now}
	return a, s.Repo.Create(ctx, a)
}
func (s Assets) Publish(ctx context.Context, id string) (domain.Asset, error) {
	a, e := s.Repo.Get(ctx, id)
	if e != nil {
		return a, e
	}
	if !a.State.CanMove(domain.AssetPublished) {
		return a, fmt.Errorf("%w: asset transition", domain.ErrConflict)
	}
	updated, e := s.Repo.Move(ctx, id, a.State, domain.AssetPublished, a.Version)
	if e != nil {
		return domain.Asset{}, e
	}
	if e = s.Audit.AddDirect(ctx, "", "data_asset", id, "publish", "accepted", requestID(ctx)); e != nil {
		return domain.Asset{}, e
	}
	return updated, nil
}
func (s Assets) Revoke(ctx context.Context, id string) (domain.Asset, error) {
	a, e := s.Repo.Get(ctx, id)
	if e != nil {
		return a, e
	}
	if !a.State.CanMove(domain.AssetRevoked) {
		return a, fmt.Errorf("%w: asset transition", domain.ErrConflict)
	}
	return s.Repo.Move(ctx, id, a.State, domain.AssetRevoked, a.Version)
}

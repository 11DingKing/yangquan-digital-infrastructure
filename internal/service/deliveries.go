package service

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/google/uuid"
	"time"
)

type Deliveries struct{ DB *sql.DB }

func (s Deliveries) Create(ctx context.Context, job, asset, target string) error {
	if target == "" {
		return fmt.Errorf("%w: target", domain.ErrInvalid)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, e := s.DB.ExecContext(ctx, `INSERT INTO deliveries(id,job_id,asset_id,target,state,checksum,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`, uuid.NewString(), job, asset, target, domain.DeliveryPending, "", now, now)
	return e
}
func (s Deliveries) Transition(ctx context.Context, id string, from, to domain.DeliveryState, checksum string) error {
	if !from.CanMove(to) {
		return domain.ErrConflict
	}
	res, e := s.DB.ExecContext(ctx, `UPDATE deliveries SET state=?,checksum=?,updated_at=? WHERE id=? AND state=?`, to, checksum, time.Now().UTC().Format(time.RFC3339), id, from)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}

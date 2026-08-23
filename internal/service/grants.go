package service

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/google/uuid"
	"time"
)

type Grants struct{ DB *sql.DB }

func (s Grants) Request(ctx context.Context, assetID, userID, purpose string) error {
	if purpose == "" {
		return fmt.Errorf("%w: purpose", domain.ErrInvalid)
	}
	_, e := s.DB.ExecContext(ctx, `INSERT INTO data_grants(id,asset_id,requester_id,state,purpose,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`, uuid.NewString(), assetID, userID, "requested", purpose, time.Now().UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339))
	return e
}
func (s Grants) Approve(ctx context.Context, id string) error {
	res, e := s.DB.ExecContext(ctx, `UPDATE data_grants SET state='approved',updated_at=? WHERE id=? AND state='requested'`, time.Now().UTC().Format(time.RFC3339), id)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrConflict
	}
	return nil
}

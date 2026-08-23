package repository

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Assets struct{ DB *sql.DB }

func (r Assets) Get(ctx context.Context, id string) (domain.Asset, error) {
	var a domain.Asset
	var state, created, updated string
	e := r.DB.QueryRowContext(ctx, `SELECT id,organization_id,name,classification,state,row_count,created_at,updated_at,version FROM data_assets WHERE id=?`, id).Scan(&a.ID, &a.OrganizationID, &a.Name, &a.Classification, &state, &a.RowCount, &created, &updated, &a.Version)
	if e == sql.ErrNoRows {
		return a, domain.ErrNotFound
	}
	if e != nil {
		return a, e
	}
	a.State = domain.AssetState(state)
	a.CreatedAt, _ = time.Parse(time.RFC3339, created)
	a.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return a, nil
}
func (r Assets) Create(ctx context.Context, a domain.Asset) error {
	_, e := r.DB.ExecContext(ctx, `INSERT INTO data_assets(id,organization_id,name,classification,state,row_count,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`, a.ID, a.OrganizationID, a.Name, a.Classification, a.State, a.RowCount, a.Version, a.CreatedAt.UTC().Format(time.RFC3339), a.UpdatedAt.UTC().Format(time.RFC3339))
	return e
}
func (r Assets) Move(ctx context.Context, id string, from, to domain.AssetState, version int) (domain.Asset, error) {
	res, e := r.DB.ExecContext(ctx, `UPDATE data_assets SET state=?,version=version+1,updated_at=? WHERE id=? AND state=? AND version=?`, to, time.Now().UTC().Format(time.RFC3339), id, from, version)
	if e != nil {
		return domain.Asset{}, e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.Asset{}, domain.ErrConflict
	}
	return r.Get(ctx, id)
}
func (r Assets) List(ctx context.Context, org string, limit int) ([]domain.Asset, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, e := r.DB.QueryContext(ctx, `SELECT id,organization_id,name,classification,state,row_count,created_at,updated_at,version FROM data_assets WHERE organization_id=? ORDER BY created_at DESC LIMIT ?`, org, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make([]domain.Asset, 0)
	for rows.Next() {
		var a domain.Asset
		var st, cr, up string
		if e = rows.Scan(&a.ID, &a.OrganizationID, &a.Name, &a.Classification, &st, &a.RowCount, &cr, &up, &a.Version); e != nil {
			return nil, e
		}
		a.State = domain.AssetState(st)
		a.CreatedAt, _ = time.Parse(time.RFC3339, cr)
		a.UpdatedAt, _ = time.Parse(time.RFC3339, up)
		out = append(out, a)
	}
	return out, rows.Err()
}

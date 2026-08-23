package repository

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Pools struct{ DB *sql.DB }

func (r Pools) Get(ctx context.Context, id string) (domain.ComputePool, error) {
	var p domain.ComputePool
	var st, cr string
	e := r.DB.QueryRowContext(ctx, `SELECT id,organization_id,name,capacity,used,state,version,created_at FROM compute_pools WHERE id=?`, id).Scan(&p.ID, &p.OrganizationID, &p.Name, &p.Capacity, &p.Used, &st, &p.Version, &cr)
	if e == sql.ErrNoRows {
		return p, domain.ErrNotFound
	}
	if e != nil {
		return p, e
	}
	p.State = domain.PoolState(st)
	p.CreatedAt, _ = time.Parse(time.RFC3339, cr)
	return p, nil
}
func (r Pools) Create(ctx context.Context, p domain.ComputePool) error {
	_, e := r.DB.ExecContext(ctx, `INSERT INTO compute_pools(id,organization_id,name,capacity,used,state,version,created_at) VALUES(?,?,?,?,?,?,?,?)`, p.ID, p.OrganizationID, p.Name, p.Capacity, p.Used, p.State, p.Version, p.CreatedAt.UTC().Format(time.RFC3339))
	return e
}
func (r Pools) Reserve(ctx context.Context, tx *sql.Tx, id string, units int64) (domain.ComputePool, error) {
	res, e := tx.ExecContext(ctx, `UPDATE compute_pools SET used=used+?,version=version+1 WHERE id=? AND state=? AND capacity-used>=?`, units, id, domain.PoolReady, units)
	if e != nil {
		return domain.ComputePool{}, e
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ComputePool{}, domain.ErrConflict
	}
	return r.GetTx(ctx, tx, id)
}
func (r Pools) Release(ctx context.Context, tx *sql.Tx, id string, units int64) error {
	_, e := tx.ExecContext(ctx, `UPDATE compute_pools SET used=CASE WHEN used>=? THEN used-? ELSE 0 END,version=version+1 WHERE id=?`, units, units, id)
	return e
}
func (r Pools) ReleaseCommitted(ctx context.Context, id string, units int64) error {
	tx, e := r.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	if e = r.Release(ctx, tx, id, units); e != nil {
		_ = tx.Rollback()
		return e
	}
	return tx.Commit()
}
func (r Pools) GetTx(ctx context.Context, tx *sql.Tx, id string) (domain.ComputePool, error) {
	var p domain.ComputePool
	var st, cr string
	e := tx.QueryRowContext(ctx, `SELECT id,organization_id,name,capacity,used,state,version,created_at FROM compute_pools WHERE id=?`, id).Scan(&p.ID, &p.OrganizationID, &p.Name, &p.Capacity, &p.Used, &st, &p.Version, &cr)
	if e != nil {
		return p, e
	}
	p.State = domain.PoolState(st)
	p.CreatedAt, _ = time.Parse(time.RFC3339, cr)
	return p, nil
}

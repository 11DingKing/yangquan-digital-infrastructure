package repository

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Sessions struct{ DB *sql.DB }

func (r Sessions) Save(ctx context.Context, s domain.Session) error {
	_, e := r.DB.ExecContext(ctx, `INSERT INTO sessions(id,user_id,token_hash,expires_at) VALUES(?,?,?,?)`, s.ID, s.UserID, s.TokenHash, s.ExpiresAt.UTC().Format(time.RFC3339))
	return e
}
func (r Sessions) Revoke(ctx context.Context, id string) error {
	res, e := r.DB.ExecContext(ctx, `UPDATE sessions SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, time.Now().UTC().Format(time.RFC3339), id)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	// Zero rows updated: either already revoked (idempotent retry) or never existed.
	// A retry that finds the session already revoked must report success so the
	// client can safely re-issue logout after a network interruption; a missing
	// session must surface as not-found rather than a silent success.
	var exists int
	if err := r.DB.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE id=?`, id).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return domain.ErrNotFound
		}
		return err
	}
	return nil
}
func (r Sessions) Find(ctx context.Context, hash string) (domain.Session, error) {
	var s domain.Session
	var exp, rev string
	e := r.DB.QueryRowContext(ctx, `SELECT s.id,s.user_id,u.organization_id,u.role,s.token_hash,s.expires_at,COALESCE(s.revoked_at,'') FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, hash).Scan(&s.ID, &s.UserID, &s.OrganizationID, &s.Role, &s.TokenHash, &exp, &rev)
	if e == sql.ErrNoRows {
		return s, domain.ErrNotFound
	}
	if e != nil {
		return s, e
	}
	x, _ := time.Parse(time.RFC3339, exp)
	s.ExpiresAt = &x
	if rev != "" {
		v, _ := time.Parse(time.RFC3339, rev)
		s.RevokedAt = &v
	}
	return s, nil
}

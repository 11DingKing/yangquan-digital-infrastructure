package repository

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Users struct{ DB *sql.DB }

func (r Users) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	var active int
	var created string
	err := r.DB.QueryRowContext(ctx, `SELECT id,organization_id,email,password_hash,role,active,created_at FROM users WHERE email=?`, email).Scan(&u.ID, &u.OrganizationID, &u.Email, &u.PasswordHash, &u.Role, &active, &created)
	if err == sql.ErrNoRows {
		return u, domain.ErrNotFound
	}
	if err != nil {
		return u, err
	}
	u.Active = active != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return u, nil
}
func (r Users) Create(ctx context.Context, u domain.User) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?,?)`, u.ID, u.OrganizationID, u.Email, u.PasswordHash, string(u.Role), boolInt(u.Active), u.CreatedAt.UTC().Format(time.RFC3339))
	return err
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

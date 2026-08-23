package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/service"
	"github.com/google/uuid"
)

type Config struct {
	OrganizationName                string
	OperatorEmail, OperatorPassword string
	AnalystEmail, AnalystPassword   string
}

func Apply(ctx context.Context, db *sql.DB, cfg Config) error {
	if empty(cfg) {
		return nil
	}
	if strings.TrimSpace(cfg.OrganizationName) == "" {
		return errors.New("bootstrap organization name required")
	}
	if cfg.OperatorEmail == "" || cfg.OperatorPassword == "" || cfg.AnalystEmail == "" || cfg.AnalystPassword == "" {
		return errors.New("both bootstrap roles require email and password")
	}
	if cfg.OperatorEmail == cfg.AnalystEmail {
		return errors.New("bootstrap role emails must differ")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var organizationID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM organizations WHERE name=?`, cfg.OrganizationName).Scan(&organizationID)
	if errors.Is(err, sql.ErrNoRows) {
		organizationID = uuid.NewString()
		_, err = tx.ExecContext(ctx, `INSERT INTO organizations(id,name,created_at) VALUES(?,?,?)`, organizationID, cfg.OrganizationName, time.Now().UTC().Format(time.RFC3339))
	}
	if err != nil {
		return fmt.Errorf("bootstrap organization: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("bootstrap organization commit: %w", err)
	}
	accounts := []struct {
		email, password string
		role            domain.Role
	}{
		{cfg.OperatorEmail, cfg.OperatorPassword, domain.RoleOperator},
		{cfg.AnalystEmail, cfg.AnalystPassword, domain.RoleAnalyst},
	}
	for _, account := range accounts {
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE email=?`, account.email).Scan(&count); err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		_, err := db.ExecContext(ctx, `INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?,?)`, uuid.NewString(), organizationID, account.email, service.PasswordHash(account.password), account.role, 1, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return fmt.Errorf("bootstrap %s: %w", account.role, err)
		}
	}
	return nil
}

func empty(cfg Config) bool {
	return cfg.OrganizationName == "" && cfg.OperatorEmail == "" && cfg.OperatorPassword == "" && cfg.AnalystEmail == "" && cfg.AnalystPassword == ""
}

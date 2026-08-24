package storage

import (
	"context"
	"database/sql"
	"fmt"
)

func Migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	var version int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&version); err != nil {
		return err
	}
	if version < 1 {
		if err := migration1(ctx, db); err != nil {
			return err
		}
		version = 1
	}
	if version < 2 {
		if err := migration2(ctx, db); err != nil {
			return err
		}
		version = 2
	}
	if version < 3 {
		if err := migration3(ctx, db); err != nil {
			return err
		}
	}
	return nil
}

func migration1(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	statements := []string{
		`CREATE TABLE organizations (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE, created_at TEXT NOT NULL)`,
		`CREATE TABLE users (id TEXT PRIMARY KEY, organization_id TEXT NOT NULL REFERENCES organizations(id), email TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, role TEXT NOT NULL, active INTEGER NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE sessions (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), token_hash TEXT NOT NULL UNIQUE, expires_at TEXT NOT NULL, revoked_at TEXT)`,
		`CREATE TABLE compute_pools (id TEXT PRIMARY KEY, organization_id TEXT NOT NULL REFERENCES organizations(id), name TEXT NOT NULL, capacity INTEGER NOT NULL, used INTEGER NOT NULL, state TEXT NOT NULL, version INTEGER NOT NULL, created_at TEXT NOT NULL, UNIQUE(organization_id,name))`,
		`CREATE TABLE data_assets (id TEXT PRIMARY KEY, organization_id TEXT NOT NULL REFERENCES organizations(id), name TEXT NOT NULL, classification TEXT NOT NULL, state TEXT NOT NULL, row_count INTEGER NOT NULL, version INTEGER NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, UNIQUE(organization_id,name))`,
		`CREATE TABLE data_grants (id TEXT PRIMARY KEY, asset_id TEXT NOT NULL REFERENCES data_assets(id), requester_id TEXT NOT NULL REFERENCES users(id), state TEXT NOT NULL, purpose TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE ai_jobs (id TEXT PRIMARY KEY, organization_id TEXT NOT NULL REFERENCES organizations(id), asset_id TEXT NOT NULL REFERENCES data_assets(id), pool_id TEXT NOT NULL REFERENCES compute_pools(id), idempotency_key TEXT NOT NULL, state TEXT NOT NULL, requested_units INTEGER NOT NULL, started_at TEXT, finished_at TEXT, error_message TEXT NOT NULL, version INTEGER NOT NULL, created_at TEXT NOT NULL, UNIQUE(organization_id,idempotency_key))`,
		`CREATE TABLE job_attempts (id TEXT PRIMARY KEY, job_id TEXT NOT NULL REFERENCES ai_jobs(id), attempt INTEGER NOT NULL, state TEXT NOT NULL, error_message TEXT NOT NULL, started_at TEXT, finished_at TEXT, UNIQUE(job_id,attempt))`,
		`CREATE TABLE scenario_events (id TEXT PRIMARY KEY, asset_id TEXT NOT NULL REFERENCES data_assets(id), vehicle_id TEXT NOT NULL, observed_at TEXT NOT NULL, payload TEXT NOT NULL, sequence INTEGER NOT NULL, UNIQUE(asset_id,vehicle_id,sequence))`,
		`CREATE TABLE quality_checks (id TEXT PRIMARY KEY, asset_id TEXT NOT NULL REFERENCES data_assets(id), status TEXT NOT NULL, score INTEGER NOT NULL, checked_at TEXT NOT NULL, checker_id TEXT NOT NULL REFERENCES users(id))`,
		`CREATE TABLE deliveries (id TEXT PRIMARY KEY, job_id TEXT NOT NULL REFERENCES ai_jobs(id), asset_id TEXT NOT NULL REFERENCES data_assets(id), target TEXT NOT NULL, state TEXT NOT NULL, checksum TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE meter_records (id TEXT PRIMARY KEY, job_id TEXT NOT NULL REFERENCES ai_jobs(id), units INTEGER NOT NULL, amount_fen INTEGER NOT NULL, recorded_at TEXT NOT NULL, UNIQUE(job_id))`,
		`CREATE TABLE audit_events (id TEXT PRIMARY KEY, actor_id TEXT REFERENCES users(id), object_type TEXT NOT NULL, object_id TEXT NOT NULL, action TEXT NOT NULL, result TEXT NOT NULL, request_id TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE outbox_messages (id TEXT PRIMARY KEY, topic TEXT NOT NULL, aggregate_id TEXT NOT NULL, payload TEXT NOT NULL, available_at TEXT NOT NULL, attempts INTEGER NOT NULL, processed_at TEXT, last_error TEXT NOT NULL)`,
		`CREATE INDEX idx_jobs_state ON ai_jobs(state,created_at)`, `CREATE INDEX idx_events_asset_time ON scenario_events(asset_id,observed_at)`, `CREATE INDEX idx_audit_object ON audit_events(object_type,object_id,created_at)`,
	}
	for _, statement := range statements {
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(1,datetime('now'))`); err != nil {
		return err
	}
	return tx.Commit()
}

func migration2(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `ALTER TABLE data_assets ADD COLUMN retention_days INTEGER NOT NULL DEFAULT 365`)
	if err != nil {
		return fmt.Errorf("migration 2: %w", err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO schema_migrations(version,applied_at) VALUES(2,datetime('now'))`)
	return err
}

func migration3(ctx context.Context, db *sql.DB) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	statements := []string{
		`ALTER TABLE outbox_messages ADD COLUMN claim_token TEXT`,
		`ALTER TABLE outbox_messages ADD COLUMN claim_expires_at TEXT`,
		`CREATE INDEX idx_outbox_available ON outbox_messages(processed_at,available_at,claim_expires_at)`,
		`INSERT INTO schema_migrations(version,applied_at) VALUES(3,datetime('now'))`,
	}
	for _, statement := range statements {
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("migration 3: %w", err)
		}
	}
	return tx.Commit()
}

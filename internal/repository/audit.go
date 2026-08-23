package repository

import (
	"context"
	"database/sql"
	"time"
)

type Audit struct{ DB *sql.DB }

func (r Audit) Add(ctx context.Context, tx *sql.Tx, actor, typ, obj, action, result, requestID string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,object_type,object_id,action,result,request_id,created_at) VALUES(?,?,?,?,?,?,?,?)`, newID(), nilIfEmpty(actor), typ, obj, action, result, requestID, time.Now().UTC().Format(time.RFC3339))
	return e
}

func (r Audit) AddCommitted(ctx context.Context, actor, typ, obj, action, result, requestID string) error {
	_, e := r.DB.ExecContext(ctx, `INSERT INTO audit_events(id,actor_id,object_type,object_id,action,result,request_id,created_at) VALUES(?,?,?,?,?,?,?,?)`, newID(), nilIfEmpty(actor), typ, obj, action, result, requestID, time.Now().UTC().Format(time.RFC3339))
	return e
}

func nilIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func newID() string { return time.Now().UTC().Format("20060102150405.000000000") }

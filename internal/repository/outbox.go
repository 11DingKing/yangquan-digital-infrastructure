package repository

import (
	"context"
	"database/sql"
	"time"
)

type Outbox struct{ DB *sql.DB }

func (r Outbox) Enqueue(ctx context.Context, tx *sql.Tx, topic, aggregate, payload string) error {
	writeCtx := context.WithoutCancel(ctx)
	_, e := tx.ExecContext(writeCtx, `INSERT INTO outbox_messages(id,topic,aggregate_id,payload,available_at,attempts,last_error) VALUES(?,?,?,?,?,?,?)`, newID(), topic, aggregate, payload, time.Now().UTC().Format(time.RFC3339), 0, "")
	return e
}
func (r Outbox) Claim(ctx context.Context, limit int) (*sql.Rows, error) {
	return r.DB.QueryContext(ctx, `SELECT id,topic,aggregate_id,payload,attempts FROM outbox_messages WHERE processed_at IS NULL AND available_at<=? ORDER BY available_at LIMIT ?`, time.Now().UTC().Format(time.RFC3339), limit)
}
func (r Outbox) Mark(ctx context.Context, id string, ok bool, errText string) error {
	if ok {
		_, e := r.DB.ExecContext(ctx, `UPDATE outbox_messages SET processed_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339), id)
		return e
	}
	_, e := r.DB.ExecContext(ctx, `UPDATE outbox_messages SET attempts=attempts+1,last_error=?,available_at=? WHERE id=?`, errText, time.Now().Add(time.Minute).UTC().Format(time.RFC3339), id)
	return e
}

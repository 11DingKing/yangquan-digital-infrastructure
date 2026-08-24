package repository

import (
	"context"
	"database/sql"
	"time"
)

type Outbox struct{ DB *sql.DB }

type OutboxMessage struct {
	ID          string
	Topic       string
	AggregateID string
	Payload     string
	Attempts    int
	ClaimToken  string
}

func (r Outbox) Enqueue(ctx context.Context, tx *sql.Tx, topic, aggregate, payload string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO outbox_messages(id,topic,aggregate_id,payload,available_at,attempts,last_error) VALUES(?,?,?,?,?,?,?)`, newID(), topic, aggregate, payload, time.Now().UTC().Format(time.RFC3339), 0, "")
	return e
}
func (r Outbox) Claim(ctx context.Context, limit int) ([]OutboxMessage, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,topic,aggregate_id,payload,attempts FROM outbox_messages WHERE processed_at IS NULL AND available_at<=? ORDER BY available_at LIMIT ?`, time.Now().UTC().Format(time.RFC3339), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := make([]OutboxMessage, 0, limit)
	for rows.Next() {
		var message OutboxMessage
		if err = rows.Scan(&message.ID, &message.Topic, &message.AggregateID, &message.Payload, &message.Attempts); err != nil {
			return nil, err
		}
		message.ClaimToken = newID()
		messages = append(messages, message)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for _, message := range messages {
		_, err = r.DB.ExecContext(ctx, `UPDATE outbox_messages SET claim_token=?,claim_expires_at=? WHERE id=?`, message.ClaimToken, time.Now().Add(30*time.Second).UTC().Format(time.RFC3339), message.ID)
		if err != nil {
			return nil, err
		}
	}
	return messages, nil
}
func (r Outbox) Mark(ctx context.Context, id, claimToken string, ok bool, errText string) error {
	if ok {
		_, e := r.DB.ExecContext(ctx, `UPDATE outbox_messages SET processed_at=?,claim_token=NULL,claim_expires_at=NULL WHERE id=?`, time.Now().UTC().Format(time.RFC3339), id)
		return e
	}
	_, e := r.DB.ExecContext(ctx, `UPDATE outbox_messages SET attempts=attempts+1,last_error=?,available_at=?,claim_token=NULL,claim_expires_at=NULL WHERE id=?`, errText, time.Now().Add(time.Minute).UTC().Format(time.RFC3339), id)
	return e
}

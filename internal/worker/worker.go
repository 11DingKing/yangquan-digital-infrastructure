package worker

import (
	"context"
	"database/sql"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"log/slog"
	"time"
)

type Worker struct {
	DB     *sql.DB
	Outbox repository.Outbox
	Log    *slog.Logger
	stop   chan struct{}
}

func New(db *sql.DB, l *slog.Logger) *Worker {
	return &Worker{DB: db, Outbox: repository.Outbox{DB: db}, Log: l, stop: make(chan struct{})}
}
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.stop:
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}
func (w *Worker) Stop() {
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
}
func (w *Worker) tick(ctx context.Context) {
	rows, e := w.Outbox.Claim(ctx, 20)
	if e != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id, topic, aggregate, payload string
		var attempts int
		if e = rows.Scan(&id, &topic, &aggregate, &payload, &attempts); e != nil {
			continue
		}
		if attempts >= 5 {
			_ = w.Outbox.Mark(ctx, id, false, "retry limit reached")
			continue
		}
		_ = w.Outbox.Mark(ctx, id, true, "")
		w.Log.Info("outbox_processed", "topic", topic, "aggregate", aggregate, "payload_bytes", len(payload))
	}
}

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
	Handle func(context.Context, repository.OutboxMessage) error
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
	messages, e := w.Outbox.Claim(ctx, 20)
	if e != nil {
		return
	}
	for _, message := range messages {
		if message.Attempts >= 5 {
			_ = w.Outbox.Mark(ctx, message.ID, message.ClaimToken, false, "retry limit reached")
			continue
		}
		if w.Handle != nil {
			if e = w.Handle(ctx, message); e != nil {
				_ = w.Outbox.Mark(ctx, message.ID, message.ClaimToken, false, e.Error())
				continue
			}
		}
		_ = w.Outbox.Mark(ctx, message.ID, message.ClaimToken, true, "")
		w.Log.Info("outbox_processed", "topic", message.Topic, "aggregate", message.AggregateID, "payload_bytes", len(message.Payload))
	}
}

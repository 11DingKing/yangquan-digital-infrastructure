package notification

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/dispatch"
)

func TestNotificationWaitsForDispatchCompletion(t *testing.T) {
	now := time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC)
	queue := New()
	queue.clock = func() time.Time { return now }

	created, err := queue.Enqueue(Message{
		ID:          "job-failed-alert-17",
		Recipient:   "https://operations.example.test/hooks/jobs",
		Template:    "ai-job-failed",
		DedupKey:    "job-17-failed",
		Payload:     `{"job_id":"job-17"}`,
		Channel:     Webhook,
		MaxAttempts: 3,
	})
	if err != nil {
		t.Fatalf("enqueue job failure alert: %v", err)
	}

	dispatcher := dispatch.New(1)
	workerCtx, stopWorkers := context.WithCancel(context.Background())
	go dispatcher.Run(workerCtx)
	defer func() {
		stopWorkers()
		dispatcher.Stop()
	}()

	runCtx, cancelRun := context.WithCancel(context.Background())
	started := make(chan struct{})
	senderCanceled := make(chan struct{})
	runDone := make(chan error, 1)
	go func() {
		runDone <- queue.RunDispatched(runCtx, dispatcher, func(ctx context.Context, message Message) error {
			if message.ID != created.ID || message.Channel != Webhook {
				return errors.New("unexpected dispatched message")
			}
			close(started)
			<-ctx.Done()
			close(senderCanceled)
			return ctx.Err()
		})
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("dispatcher did not start webhook sender")
	}
	if got, ok := queue.Get(created.ID); !ok || got.State != Sending {
		t.Fatalf("message completed before webhook response: %+v", got)
	}
	select {
	case err := <-runDone:
		t.Fatalf("notification run returned before webhook sender: %v", err)
	default:
	}

	cancelRun()
	select {
	case <-senderCanceled:
	case <-time.After(time.Second):
		t.Fatal("webhook sender did not observe cancellation")
	}
	select {
	case err := <-runDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("run cancellation error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("notification run did not finish after cancellation")
	}
	canceled, ok := queue.Get(created.ID)
	if !ok || canceled.State != Retry {
		t.Fatalf("canceled delivery state = %+v, want retry", canceled)
	}
	if !strings.Contains(canceled.LastError, context.Canceled.Error()) {
		t.Fatalf("canceled delivery error = %q", canceled.LastError)
	}

	now = now.Add(3 * time.Second)
	var successfulSends atomic.Int32
	if err := queue.RunDispatched(context.Background(), dispatcher, func(context.Context, Message) error {
		successfulSends.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("retry successful webhook delivery: %v", err)
	}
	delivered, ok := queue.Get(created.ID)
	if !ok || delivered.State != Sent || delivered.LastError != "" {
		t.Fatalf("delivered message = %+v", delivered)
	}
	if successfulSends.Load() != 1 {
		t.Fatalf("successful sender calls = %d, want 1", successfulSends.Load())
	}

	same, err := queue.Enqueue(Message{
		ID: "duplicate-alert", Recipient: "ignored", Template: "ignored",
		DedupKey: created.DedupKey, Channel: Webhook,
	})
	if err != nil || same.ID != created.ID || same.State != Sent {
		t.Fatalf("deduplicated alert = %+v, err = %v", same, err)
	}

	immediate := New()
	fast, err := immediate.Enqueue(Message{
		ID: "job-failed-alert-18", Recipient: "ops", Template: "ai-job-failed",
		DedupKey: "job-18-failed", Channel: Webhook,
	})
	if err != nil {
		t.Fatalf("enqueue immediate alert: %v", err)
	}
	if err := immediate.RunDispatched(context.Background(), dispatcher, func(context.Context, Message) error { return nil }); err != nil {
		t.Fatalf("immediate webhook delivery: %v", err)
	}
	if got, ok := immediate.Get(fast.ID); !ok || got.State != Sent {
		t.Fatalf("immediate delivery = %+v", got)
	}
}

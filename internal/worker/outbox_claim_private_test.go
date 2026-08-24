package worker

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/repository"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/storage"
)

func TestOutboxWorkerClaimsExactlyOnceAcrossNodes(t *testing.T) {
	ctx := context.Background()
	databasePath := filepath.Join(t.TempDir(), "shared-outbox.db")
	firstDB, err := storage.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer firstDB.Close()
	if err = storage.Migrate(ctx, firstDB); err != nil {
		t.Fatal(err)
	}
	secondDB, err := storage.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer secondDB.Close()

	availableAt := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err = firstDB.ExecContext(ctx, `INSERT INTO outbox_messages(id,topic,aggregate_id,payload,available_at,attempts,last_error) VALUES(?,?,?,?,?,?,?)`, "dispatch-1", "job.dispatch", "job-42", `{"job_id":"job-42"}`, availableAt, 0, ""); err != nil {
		t.Fatal(err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan struct{})
	secondHandled := make(chan struct{}, 1)
	secondDone := make(chan struct{})

	first := New(firstDB, logger)
	first.Handle = func(_ context.Context, message repository.OutboxMessage) error {
		if message.AggregateID != "job-42" {
			t.Errorf("first worker received aggregate %q", message.AggregateID)
		}
		close(firstEntered)
		<-releaseFirst
		return errors.New("dispatcher unavailable")
	}
	second := New(secondDB, logger)
	second.Handle = func(_ context.Context, message repository.OutboxMessage) error {
		if message.AggregateID != "job-42" {
			t.Errorf("second worker received aggregate %q", message.AggregateID)
		}
		secondHandled <- struct{}{}
		return nil
	}

	go func() {
		defer close(firstDone)
		first.tick(ctx)
	}()
	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("first worker never entered the dispatch handler")
	}
	go func() {
		defer close(secondDone)
		second.tick(ctx)
	}()

	duplicateDispatch := false
	select {
	case <-secondHandled:
		duplicateDispatch = true
	case <-secondDone:
	case <-time.After(5 * time.Second):
		close(releaseFirst)
		t.Fatal("second worker neither completed its claim nor invoked the handler")
	}
	close(releaseFirst)
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("failed owner did not release the outbox event")
	}
	select {
	case <-secondDone:
	case <-time.After(5 * time.Second):
		t.Fatal("second worker did not finish")
	}

	var processedAt, claimToken sql.NullString
	var attempts int
	var lastError string
	if err = firstDB.QueryRowContext(ctx, `SELECT processed_at,attempts,last_error,claim_token FROM outbox_messages WHERE id=?`, "dispatch-1").Scan(&processedAt, &attempts, &lastError, &claimToken); err != nil {
		t.Fatal(err)
	}
	if duplicateDispatch {
		t.Fatalf("two workers invoked the downstream handler for job-42; processed=%v attempts=%d last_error=%q", processedAt.Valid, attempts, lastError)
	}
	if processedAt.Valid || attempts != 1 || lastError != "dispatcher unavailable" || claimToken.Valid {
		t.Fatalf("failed owner must leave one retryable event: processed=%v attempts=%d last_error=%q claim=%q", processedAt.Valid, attempts, lastError, claimToken.String)
	}

	if _, err = firstDB.ExecContext(ctx, `UPDATE outbox_messages SET available_at=? WHERE id=?`, availableAt, "dispatch-1"); err != nil {
		t.Fatal(err)
	}
	var successfulDispatches atomic.Int32
	retry := New(secondDB, logger)
	retry.Handle = func(_ context.Context, message repository.OutboxMessage) error {
		if message.AggregateID != "job-42" && message.AggregateID != "job-43" {
			t.Errorf("retry worker received aggregate %q", message.AggregateID)
		}
		successfulDispatches.Add(1)
		return nil
	}
	retry.tick(ctx)
	retry.tick(ctx)
	if got := successfulDispatches.Load(); got != 1 {
		t.Fatalf("retry should dispatch job-42 once, got %d successful handler calls", got)
	}
	if err = firstDB.QueryRowContext(ctx, `SELECT processed_at,attempts FROM outbox_messages WHERE id=?`, "dispatch-1").Scan(&processedAt, &attempts); err != nil {
		t.Fatal(err)
	}
	if !processedAt.Valid || attempts != 1 {
		t.Fatalf("successful retry must process the original event once: processed=%v attempts=%d", processedAt.Valid, attempts)
	}

	if _, err = firstDB.ExecContext(ctx, `INSERT INTO outbox_messages(id,topic,aggregate_id,payload,available_at,attempts,last_error) VALUES(?,?,?,?,?,?,?)`, "dispatch-2", "job.dispatch", "job-43", `{"job_id":"job-43"}`, availableAt, 0, ""); err != nil {
		t.Fatal(err)
	}
	retry.tick(ctx)
	if got := successfulDispatches.Load(); got != 2 {
		t.Fatalf("an unrelated event should remain dispatchable, got %d total successful calls", got)
	}
	if err = firstDB.QueryRowContext(ctx, `SELECT processed_at FROM outbox_messages WHERE id=?`, "dispatch-2").Scan(&processedAt); err != nil {
		t.Fatal(err)
	}
	if !processedAt.Valid {
		t.Fatal("unrelated outbox event was not marked processed")
	}
}

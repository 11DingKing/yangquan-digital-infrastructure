package operations

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/dispatch"
)

func TestDispatchHandoffKeepsAssignedTaskRetryable(t *testing.T) {
	board := New()
	if err := board.Create(Task{ID: "exception-1", AssetID: "asset-1", Assignee: "operator", DueAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := board.Assign("exception-1", "operator", 1); err != nil {
		t.Fatal(err)
	}

	stopped := dispatch.New(1)
	stopped.Stop()
	err := NewExecutor(board, stopped).Enqueue(context.Background(), "exception-1", 2)
	if !errors.Is(err, dispatch.ErrStopped) {
		t.Fatalf("stopped handoff error = %v", err)
	}
	got, ok := board.Get("exception-1")
	if !ok || got.State != Assigned || got.Version != 2 || got.Assignee != "operator" {
		t.Fatalf("rejected handoff consumed assignment: ok=%v task=%+v", ok, got)
	}

	worker := dispatch.New(1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(finished)
	}()
	if err := NewExecutor(board, worker).Enqueue(ctx, "exception-1", 2); err != nil {
		t.Fatal(err)
	}
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		got, _ = board.Get("exception-1")
		if got.State == Done && got.Version == 4 {
			break
		}
		select {
		case <-deadline.C:
			t.Fatalf("accepted task did not complete: %+v", got)
		case <-ticker.C:
		}
	}
	cancel()
	worker.Stop()
	<-finished
	if err := board.Complete("exception-1", 4); err == nil {
		t.Fatal("duplicate completion was accepted")
	}
	if err := NewExecutor(board, worker).Enqueue(context.Background(), "exception-1", 2); err == nil {
		t.Fatal("duplicate submission was accepted")
	}
}

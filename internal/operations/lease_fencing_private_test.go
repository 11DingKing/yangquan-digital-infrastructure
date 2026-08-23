package operations_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/lease"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/operations"
)

type blockingAuthorizer struct {
	manager *lease.Manager
	checked chan struct{}
	release chan struct{}
	once    sync.Once
}

func (a *blockingAuthorizer) Authorize(ctx context.Context, token lease.Lease) error {
	if err := a.manager.Authorize(ctx, token); err != nil {
		return err
	}
	a.once.Do(func() {
		close(a.checked)
		<-a.release
	})
	return nil
}

func startIncidentTask(t *testing.T, board *operations.Board, id string) {
	t.Helper()
	if err := board.Create(operations.Task{ID: id, AssetID: "ai-job-42", DueAt: time.Unix(1_800_000_000, 0)}); err != nil {
		t.Fatalf("create incident task: %v", err)
	}
	if err := board.Assign(id, "worker-a", 1); err != nil {
		t.Fatalf("assign incident task: %v", err)
	}
	if err := board.Start(id, 2); err != nil {
		t.Fatalf("start incident task: %v", err)
	}
}

func TestExpiredLeaseCannotCompleteAfterTakeover(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1_700_000_000, 0).UTC()
	manager := lease.NewManagerWithClock(func() time.Time { return now })
	board := operations.New()
	startIncidentTask(t, board, "incident-old")

	oldLease, err := manager.Acquire(ctx, "incident-old", "worker-a", time.Minute)
	if err != nil {
		t.Fatalf("acquire original lease: %v", err)
	}
	authorizer := &blockingAuthorizer{
		manager: manager,
		checked: make(chan struct{}),
		release: make(chan struct{}),
	}
	oldResult := make(chan error, 1)
	go func() {
		oldResult <- board.CompleteWithLease(ctx, "incident-old", 3, oldLease, authorizer)
	}()

	<-authorizer.checked
	now = now.Add(2 * time.Minute)
	currentLease, err := manager.Acquire(ctx, "incident-old", "worker-a", time.Minute)
	if err != nil {
		t.Fatalf("take over expired lease: %v", err)
	}
	if currentLease.Generation <= oldLease.Generation {
		t.Fatalf("takeover did not advance generation: old=%d current=%d", oldLease.Generation, currentLease.Generation)
	}
	close(authorizer.release)

	if err := <-oldResult; !errors.Is(err, lease.ErrLeaseChanged) {
		t.Fatalf("expired generation completed after takeover: %v", err)
	}
	got, ok := board.Get("incident-old")
	if !ok || got.State != operations.InProgress || got.Version != 3 {
		t.Fatalf("stale completion changed task: %#v, found=%v", got, ok)
	}
	if err := board.CompleteWithLease(ctx, "incident-old", 3, currentLease, manager); err != nil {
		t.Fatalf("current lease could not complete task: %v", err)
	}
	got, _ = board.Get("incident-old")
	if got.State != operations.Done || got.Version != 4 {
		t.Fatalf("current lease did not own final state: %#v", got)
	}
	if err := manager.Release(ctx, oldLease); !errors.Is(err, lease.ErrLeaseChanged) {
		t.Fatalf("expired lease released current ownership: %v", err)
	}

	startIncidentTask(t, board, "incident-renewed")
	freshLease, err := manager.Acquire(ctx, "incident-renewed", "worker-b", time.Minute)
	if err != nil {
		t.Fatalf("acquire renewable lease: %v", err)
	}
	renewedLease, err := manager.Renew(ctx, freshLease, time.Minute)
	if err != nil {
		t.Fatalf("renew current lease: %v", err)
	}
	if err := board.CompleteWithLease(ctx, "incident-renewed", 3, renewedLease, manager); err != nil {
		t.Fatalf("renewed current lease could not complete task: %v", err)
	}
}

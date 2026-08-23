package operations

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/lease"
)

type State string

const (
	Queued     State = "queued"
	Assigned   State = "assigned"
	InProgress State = "in_progress"
	Done       State = "done"
	Aborted    State = "aborted"
)

type Task struct {
	ID, AssetID, Assignee string
	State                 State
	Version               int
	DueAt                 time.Time
	UpdatedAt             time.Time
}
type Board struct {
	mu    sync.RWMutex
	tasks map[string]Task
}

func New() *Board { return &Board{tasks: make(map[string]Task)} }
func (b *Board) Create(t Task) error {
	if t.ID == "" || t.AssetID == "" || t.DueAt.IsZero() {
		return errors.New("task fields required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.tasks[t.ID]; ok {
		return errors.New("task exists")
	}
	t.State = Queued
	t.Version = 1
	t.UpdatedAt = time.Now().UTC()
	b.tasks[t.ID] = t
	return nil
}
func (b *Board) Assign(id, assignee string, version int) error {
	return b.move(id, Queued, Assigned, assignee, version)
}
func (b *Board) Start(id string, version int) error {
	return b.move(id, Assigned, InProgress, "", version)
}
func (b *Board) Complete(id string, version int) error {
	return b.move(id, InProgress, Done, "", version)
}
func (b *Board) CompleteWithLease(ctx context.Context, id string, version int, token lease.Lease, authorizer lease.Authorizer) error {
	if authorizer == nil {
		return errors.New("lease authorizer required")
	}
	if err := authorizer.Authorize(ctx, token); err != nil {
		return fmt.Errorf("authorize task completion: %w", err)
	}
	return b.move(id, InProgress, Done, "", version)
}
func (b *Board) Abort(id string, version int) error { return b.move(id, Queued, Aborted, "", version) }
func (b *Board) move(id string, from, to State, assignee string, version int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return errors.New("task missing")
	}
	if t.State != from || t.Version != version {
		return errors.New("task conflict")
	}
	if to == Assigned && assignee == "" {
		return fmt.Errorf("assignee required")
	}
	t.State = to
	t.Version++
	if assignee != "" {
		t.Assignee = assignee
	}
	t.UpdatedAt = time.Now().UTC()
	b.tasks[id] = t
	return nil
}
func (b *Board) Get(id string) (Task, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	t, ok := b.tasks[id]
	return t, ok
}

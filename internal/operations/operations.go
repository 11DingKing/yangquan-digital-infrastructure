package operations

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/dispatch"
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

// Executor hands assigned operations tasks to the bounded worker dispatcher.
// The dispatcher owns execution after Submit accepts the task.
type Executor struct {
	Board      *Board
	Dispatcher *dispatch.Dispatcher
}

func NewExecutor(board *Board, dispatcher *dispatch.Dispatcher) *Executor {
	return &Executor{Board: board, Dispatcher: dispatcher}
}

func (e *Executor) Enqueue(ctx context.Context, id string, version int) error {
	if e == nil || e.Board == nil || e.Dispatcher == nil {
		return errors.New("executor unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := e.Board.Start(id, version); err != nil {
		return err
	}
	return e.Dispatcher.Submit(dispatch.Task{
		ID:       id,
		Accepted: func() {},
		Run: func(workerCtx context.Context) error {
			if err := workerCtx.Err(); err != nil {
				return err
			}
			return e.Board.Complete(id, version+1)
		},
	})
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

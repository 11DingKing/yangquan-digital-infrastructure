package compensation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type State string

const (
	Pending          State = "pending"
	Running          State = "running"
	Succeeded        State = "succeeded"
	Retrying         State = "retrying"
	PermanentFailure State = "permanent_failure"
)

type Action struct {
	ID, WorkflowID, Name, Payload     string
	State                             State
	Attempts, MaxAttempts, Version    int
	AvailableAt, CreatedAt, UpdatedAt time.Time
	LastError                         string
}
type Queue struct {
	mu      sync.Mutex
	actions map[string]Action
	clock   func() time.Time
}

func New() *Queue { return &Queue{actions: make(map[string]Action), clock: time.Now} }
func (q *Queue) Add(a Action) error {
	if a.ID == "" || a.WorkflowID == "" || a.Name == "" {
		return errors.New("compensation fields required")
	}
	if a.MaxAttempts <= 0 {
		a.MaxAttempts = 5
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.actions[a.ID]; ok {
		return errors.New("compensation exists")
	}
	now := q.clock().UTC()
	a.State = Pending
	a.Version = 1
	a.AvailableAt = now
	a.CreatedAt = now
	a.UpdatedAt = now
	q.actions[a.ID] = a
	return nil
}

// AddBatch hands a workflow's completed-step compensations to the queue.
// It is all-or-nothing: either every action is durably registered, or the
// queue is left untouched and an error is returned, so a partial batch can
// never leak to the compensation worker.
func (q *Queue) AddBatch(actions []Action) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(actions) == 0 {
		return nil
	}
	now := q.clock().UTC()
	pending := make([]Action, 0, len(actions))
	for _, a := range actions {
		if a.ID == "" || a.WorkflowID == "" || a.Name == "" {
			return fmt.Errorf("add compensation %s: compensation fields required", a.ID)
		}
		if _, ok := q.actions[a.ID]; ok {
			return fmt.Errorf("add compensation %s: compensation exists", a.ID)
		}
		if a.MaxAttempts <= 0 {
			a.MaxAttempts = 5
		}
		a.State = Pending
		a.Version = 1
		a.AvailableAt = now
		a.CreatedAt = now
		a.UpdatedAt = now
		pending = append(pending, a)
	}
	for _, a := range pending {
		q.actions[a.ID] = a
	}
	return nil
}

func (q *Queue) Claim(limit int, now time.Time) []Action {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := []Action{}
	for _, a := range q.actions {
		if (a.State == Pending || a.State == Retrying) && !a.AvailableAt.After(now) {
			items = append(items, a)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].WorkflowID != items[j].WorkflowID {
			return items[i].WorkflowID < items[j].WorkflowID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	for i, a := range items {
		a.State = Running
		a.Attempts++
		a.Version++
		a.UpdatedAt = now.UTC()
		q.actions[a.ID] = a
		items[i] = a
	}
	return items
}
func (q *Queue) Finish(id string, version int, err error) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	a, ok := q.actions[id]
	if !ok {
		return errors.New("compensation missing")
	}
	if a.State != Running || a.Version != version {
		return errors.New("compensation conflict")
	}
	now := q.clock().UTC()
	if err == nil {
		a.State = Succeeded
		a.LastError = ""
	} else {
		a.LastError = err.Error()
		if a.Attempts >= a.MaxAttempts {
			a.State = PermanentFailure
		} else {
			a.State = Retrying
			a.AvailableAt = now.Add(time.Duration(1<<min(a.Attempts, 8)) * time.Second)
		}
	}
	a.Version++
	a.UpdatedAt = now
	q.actions[id] = a
	return nil
}
func (q *Queue) Run(ctx context.Context, perform func(context.Context, Action) error) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		items := q.Claim(20, q.clock())
		if len(items) == 0 {
			return nil
		}
		for _, a := range items {
			if err := q.Finish(a.ID, a.Version, perform(ctx, a)); err != nil {
				return fmt.Errorf("finish %s: %w", a.ID, err)
			}
		}
	}
}
func (q *Queue) Get(id string) (Action, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	a, ok := q.actions[id]
	return a, ok
}
func (q *Queue) Failures() []Action {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []Action{}
	for _, a := range q.actions {
		if a.State == PermanentFailure {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.Before(out[j].UpdatedAt) })
	return out
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

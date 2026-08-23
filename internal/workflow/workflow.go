package workflow

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type Status string

const (
	Planned   Status = "planned"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
	Cancelled Status = "cancelled"
)

type Step struct {
	Name       string
	Run        func(context.Context) error
	Compensate func(context.Context) error
}
type Run struct {
	ID                    string
	Status                Status
	Current               int
	StartedAt, FinishedAt *time.Time
	Err                   error
}
type Engine struct {
	mu   sync.Mutex
	runs map[string]Run
}

func New() *Engine { return &Engine{runs: make(map[string]Run)} }
func (e *Engine) Create(id string) error {
	if id == "" {
		return errors.New("run id required")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.runs[id]; ok {
		return errors.New("run exists")
	}
	e.runs[id] = Run{ID: id, Status: Planned}
	return nil
}
func (e *Engine) Get(id string) (Run, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.runs[id]
	return r, ok
}
func (e *Engine) Execute(ctx context.Context, id string, steps []Step) error {
	if len(steps) == 0 {
		return errors.New("workflow needs steps")
	}
	e.mu.Lock()
	r, ok := e.runs[id]
	if !ok {
		e.mu.Unlock()
		return errors.New("run missing")
	}
	if r.Status != Planned {
		e.mu.Unlock()
		return fmt.Errorf("run is %s", r.Status)
	}
	r.Status = Running
	now := time.Now().UTC()
	r.StartedAt = &now
	e.runs[id] = r
	e.mu.Unlock()
	completed := []Step{}
	for index, step := range steps {
		if err := ctx.Err(); err != nil {
			e.fail(id, err)
			e.compensate(ctx, completed)
			return err
		}
		if step.Run == nil {
			e.fail(id, errors.New("step has no action"))
			e.compensate(ctx, completed)
			return errors.New("step has no action")
		}
		e.mu.Lock()
		r = e.runs[id]
		r.Current = index
		e.runs[id] = r
		e.mu.Unlock()
		if err := step.Run(ctx); err != nil {
			e.fail(id, err)
			e.compensate(ctx, completed)
			return err
		}
		completed = append(completed, step)
	}
	e.mu.Lock()
	r = e.runs[id]
	r.Status = Succeeded
	finished := time.Now().UTC()
	r.FinishedAt = &finished
	e.runs[id] = r
	e.mu.Unlock()
	return nil
}
func (e *Engine) fail(id string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r := e.runs[id]
	r.Status = Failed
	r.Err = err
	finished := time.Now().UTC()
	r.FinishedAt = &finished
	e.runs[id] = r
}
func (e *Engine) compensate(ctx context.Context, steps []Step) {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Compensate != nil {
			_ = steps[i].Compensate(ctx)
		}
	}
}

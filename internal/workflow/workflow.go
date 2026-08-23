package workflow

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/compensation"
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
	Name               string
	Run                func(context.Context) error
	Compensate         func(context.Context) error
	CompensationAction *compensation.Action
}
type Run struct {
	ID                    string
	Status                Status
	Current               int
	StartedAt, FinishedAt *time.Time
	Err                   error
}
type Engine struct {
	mu                sync.Mutex
	runs              map[string]Run
	compensationQueue *compensation.Queue
}

func New() *Engine { return &Engine{runs: make(map[string]Run)} }
func NewWithCompensationQueue(queue *compensation.Queue) *Engine {
	return &Engine{runs: make(map[string]Run), compensationQueue: queue}
}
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
			if e.compensationQueue == nil {
				e.compensate(ctx, completed)
			} else if handoffErr := e.compensationQueue.AddBatch(compensationActions(id, completed)); handoffErr != nil {
				return fmt.Errorf("handoff compensations: %w", handoffErr)
			}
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

func (e *Engine) RetryCompensationHandoff(id string, actions []compensation.Action) error {
	e.mu.Lock()
	r, ok := e.runs[id]
	e.mu.Unlock()
	if !ok {
		return errors.New("run missing")
	}
	if r.Status != Running || r.Err == nil {
		return fmt.Errorf("run is %s", r.Status)
	}
	if e.compensationQueue == nil {
		return errors.New("compensation queue missing")
	}
	if err := e.compensationQueue.AddBatch(actions); err != nil {
		return fmt.Errorf("handoff compensations: %w", err)
	}
	e.fail(id, r.Err)
	return r.Err
}

func compensationActions(workflowID string, steps []Step) []compensation.Action {
	actions := make([]compensation.Action, 0, len(steps))
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].CompensationAction == nil {
			continue
		}
		action := *steps[i].CompensationAction
		action.WorkflowID = workflowID
		actions = append(actions, action)
	}
	return actions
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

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
			return e.failHandoff(ctx, id, err, completed)
		}
		if step.Run == nil {
			return e.failHandoff(ctx, id, errors.New("step has no action"), completed)
		}
		e.mu.Lock()
		r = e.runs[id]
		r.Current = index
		e.runs[id] = r
		e.mu.Unlock()
		if err := step.Run(ctx); err != nil {
			return e.failHandoff(ctx, id, err, completed)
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

// failHandoff transitions a failed run to the terminal Failed state only once
// the compensations for every step completed so far have been reliably handed
// off. When a compensation queue is configured the all-or-nothing batch must
// succeed before the run becomes terminal; if the handoff fails the run stays
// Running with the step error recorded so it can be resumed and the handoff
// retried, and no partial batch is left behind. Without a queue the inline
// compensators run immediately. The run never reaches Succeeded on this path,
// so a successful workflow never produces compensations.
func (e *Engine) failHandoff(ctx context.Context, id string, stepErr error, completed []Step) error {
	actions := compensationActions(id, completed)
	if e.compensationQueue == nil {
		e.fail(id, stepErr)
		e.compensate(ctx, completed)
		return stepErr
	}
	if handoffErr := e.compensationQueue.AddBatch(actions); handoffErr != nil {
		// Handoff not yet reliable: keep the run resumable and surface the
		// handoff failure. AddBatch is atomic, so nothing partial was left.
		e.mu.Lock()
		r := e.runs[id]
		r.Err = stepErr
		e.runs[id] = r
		e.mu.Unlock()
		return fmt.Errorf("handoff compensations: %w", handoffErr)
	}
	e.fail(id, stepErr)
	return stepErr
}

func (e *Engine) RetryCompensationHandoff(id string, actions []compensation.Action) error {
	e.mu.Lock()
	r, ok := e.runs[id]
	e.mu.Unlock()
	if !ok {
		return errors.New("run missing")
	}
	if r.Err == nil {
		return fmt.Errorf("run is %s", r.Status)
	}
	// A run whose handoff already succeeded reached Failed; only a run left
	// Running while awaiting a reliable handoff may be resumed here.
	if r.Status != Running {
		return fmt.Errorf("run is %s", r.Status)
	}
	if e.compensationQueue == nil {
		return errors.New("compensation queue missing")
	}
	if err := e.compensationQueue.AddBatch(actions); err != nil {
		// Still not reliable: stay resumable, leave no partial batch.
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

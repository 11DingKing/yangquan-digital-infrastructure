package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/compensation"
)

func TestWorkflowSuccess(t *testing.T) {
	e := New()
	if e.Create("r") != nil {
		t.Fatal("create")
	}
	n := 0
	err := e.Execute(context.Background(), "r", []Step{{Name: "reserve", Run: func(context.Context) error { n++; return nil }}, {Name: "dispatch", Run: func(context.Context) error { n++; return nil }}})
	if err != nil || n != 2 {
		t.Fatal(err, n)
	}
	r, _ := e.Get("r")
	if r.Status != Succeeded || r.Current != 1 {
		t.Fatal(r)
	}
}
func TestWorkflowCompensation(t *testing.T) {
	e := New()
	_ = e.Create("r")
	comp := 0
	err := e.Execute(context.Background(), "r", []Step{{Name: "a", Run: func(context.Context) error { return nil }, Compensate: func(context.Context) error { comp++; return nil }}, {Name: "b", Run: func(context.Context) error { return errors.New("fail") }}})
	if err == nil || comp != 1 {
		t.Fatal(err, comp)
	}
	r, _ := e.Get("r")
	if r.Status != Failed {
		t.Fatal(r)
	}
}
func TestWorkflowCancel(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	c()
	e := New()
	_ = e.Create("r")
	if e.Execute(ctx, "r", []Step{{Name: "a", Run: func(context.Context) error { return nil }}}) == nil {
		t.Fatal("cancel")
	}
}

func TestCompensationHandoffOnlyTerminalAfterFullBatch(t *testing.T) {
	q := compensation.New()
	e := NewWithCompensationQueue(q)
	_ = e.Create("r")

	steps := []Step{
		{Name: "reserve", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-reserve", Name: "release"}},
		{Name: "deliver", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-deliver", Name: "vacate"}},
		{Name: "vehicles", Run: func(context.Context) error { return errors.New("boom") }, CompensationAction: &compensation.Action{ID: "c-vehicles", Name: "discard"}},
	}
	if err := e.Execute(context.Background(), "r", steps); err == nil {
		t.Fatal("expected step failure")
	}
	r, _ := e.Get("r")
	if r.Status != Failed {
		t.Fatalf("run must be terminal only after full handoff; got %s", r.Status)
	}
	for _, want := range []string{"c-reserve", "c-deliver"} {
		if a, ok := q.Get(want); !ok || a.State != compensation.Pending {
			t.Fatalf("compensation %s not handed off: %+v", want, a)
		}
	}
	if a, ok := q.Get("c-vehicles"); ok {
		t.Fatalf("failed step must not produce compensation: %+v", a)
	}
}

func TestCompensationHandoffPartialOnTransientFailure(t *testing.T) {
	// A mid-batch collision forces the atomic AddBatch to reject wholesale,
	// standing in for a transient registration failure (e.g. a constraint
	// error during enqueue). No half batch may leak to the worker.
	broken := compensation.New()
	_ = broken.Add(compensation.Action{ID: "c-deliver", WorkflowID: "r", Name: "vacate"})

	e := NewWithCompensationQueue(broken)
	_ = e.Create("r")

	steps := []Step{
		{Name: "reserve", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-reserve", Name: "release"}},
		{Name: "deliver", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-deliver", Name: "vacate"}},
		{Name: "vehicles", Run: func(context.Context) error { return errors.New("boom") }, CompensationAction: &compensation.Action{ID: "c-vehicles", Name: "discard"}},
	}
	if err := e.Execute(context.Background(), "r", steps); err == nil {
		t.Fatal("expected handoff failure")
	}
	r, _ := e.Get("r")
	if r.Status != Running {
		t.Fatalf("run must stay resumable when handoff failed; got %s", r.Status)
	}
	if r.Err == nil || r.Err.Error() != "boom" {
		t.Fatalf("step error must be retained; got %v", r.Err)
	}
	// No partial batch: the clean step's compensation must not leak.
	if a, ok := broken.Get("c-reserve"); ok {
		t.Fatalf("partial action c-reserve leaked: %+v", a)
	}
}

func TestCompensationHandoffResumeAfterFaultClears(t *testing.T) {
	broken := compensation.New()
	_ = broken.Add(compensation.Action{ID: "c-deliver", WorkflowID: "r", Name: "vacate"})

	e := NewWithCompensationQueue(broken)
	_ = e.Create("r")

	stepErr := errors.New("boom")
	steps := []Step{
		{Name: "reserve", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-reserve", Name: "release"}},
		{Name: "deliver", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-deliver", Name: "vacate"}},
		{Name: "vehicles", Run: func(context.Context) error { return stepErr }, CompensationAction: &compensation.Action{ID: "c-vehicles", Name: "discard"}},
	}
	if err := e.Execute(context.Background(), "r", steps); err == nil {
		t.Fatal("expected first handoff to fail")
	}
	if r, _ := e.Get("r"); r.Status == Failed {
		t.Fatal("run must not be terminal before reliable handoff")
	}
	// Fault clears: swap in a clean queue and re-attempt the handoff. The
	// run must now reach terminal only once the full batch is handed off.
	fresh := compensation.New()
	e.compensationQueue = fresh
	actions := compensationActions("r", steps[:2])
	if err := e.RetryCompensationHandoff("r", actions); !errors.Is(err, stepErr) {
		t.Fatalf("resume must surface original step error; got %v", err)
	}
	r, _ := e.Get("r")
	if r.Status != Failed {
		t.Fatalf("run must be terminal after reliable handoff; got %s", r.Status)
	}
	for _, want := range []string{"c-reserve", "c-deliver"} {
		if a, ok := fresh.Get(want); !ok || a.State != compensation.Pending {
			t.Fatalf("compensation %s not handed off after resume: %+v", want, a)
		}
	}
}

func TestSuccessfulWorkflowRegistersNoCompensations(t *testing.T) {
	q := compensation.New()
	e := NewWithCompensationQueue(q)
	_ = e.Create("r")

	steps := []Step{
		{Name: "reserve", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-reserve", Name: "release"}},
		{Name: "deliver", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-deliver", Name: "vacate"}},
		{Name: "vehicles", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "c-vehicles", Name: "discard"}},
	}
	if err := e.Execute(context.Background(), "r", steps); err != nil {
		t.Fatal(err)
	}
	r, _ := e.Get("r")
	if r.Status != Succeeded {
		t.Fatalf("got %s", r.Status)
	}
	for _, want := range []string{"c-reserve", "c-deliver", "c-vehicles"} {
		if a, ok := q.Get(want); ok {
			t.Fatalf("successful run must not register compensation %s: %+v", want, a)
		}
	}
}


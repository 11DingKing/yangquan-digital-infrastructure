package workflow_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/compensation"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/workflow"
)

func TestWorkflowFailureWaitsForCompleteCompensationHandoff(t *testing.T) {
	ctx := context.Background()
	stepFailure := errors.New("vehicle event manifest unavailable")
	queue := compensation.New()
	engine := workflow.NewWithCompensationQueue(queue)
	if err := engine.Create("recovery-42"); err != nil {
		t.Fatalf("create recovery run: %v", err)
	}

	steps := []workflow.Step{
		{
			Name: "prepare-delivery-space",
			Run:  func(context.Context) error { return nil },
			CompensationAction: &compensation.Action{
				Name: "cleanup-delivery-space",
			},
		},
		{
			Name: "reserve-compute",
			Run:  func(context.Context) error { return nil },
			CompensationAction: &compensation.Action{
				ID: "release-capacity", Name: "release-capacity",
			},
		},
		{
			Name: "generate-vehicle-event-manifest",
			Run:  func(context.Context) error { return stepFailure },
		},
	}

	err := engine.Execute(ctx, "recovery-42", steps)
	if err == nil || !strings.Contains(err.Error(), "handoff compensations") {
		t.Fatalf("expected compensation handoff error, got %v", err)
	}
	run, ok := engine.Get("recovery-42")
	if !ok {
		t.Fatal("recovery run disappeared after handoff failure")
	}
	if run.Status != workflow.Running {
		t.Errorf("handoff failure published terminal status: %s", run.Status)
	}
	if !errors.Is(run.Err, stepFailure) {
		t.Errorf("original workflow error was not retained: %v", run.Err)
	}
	if action, exists := queue.Get("release-capacity"); exists {
		t.Errorf("partial compensation survived rejected batch: %+v", action)
	}

	corrected := []compensation.Action{
		{ID: "release-capacity", WorkflowID: "recovery-42", Name: "release-capacity"},
		{ID: "cleanup-delivery-space", WorkflowID: "recovery-42", Name: "cleanup-delivery-space"},
	}
	err = engine.RetryCompensationHandoff("recovery-42", corrected)
	if !errors.Is(err, stepFailure) {
		t.Fatalf("retry did not return the original workflow error: %v", err)
	}
	run, _ = engine.Get("recovery-42")
	if run.Status != workflow.Failed || !errors.Is(run.Err, stepFailure) {
		t.Fatalf("complete handoff did not preserve the terminal failure: %+v", run)
	}
	for _, id := range []string{"release-capacity", "cleanup-delivery-space"} {
		action, exists := queue.Get(id)
		if !exists || action.WorkflowID != "recovery-42" || action.State != compensation.Pending {
			t.Fatalf("compensation %q was not handed off exactly once: %+v, exists=%v", id, action, exists)
		}
	}

	successQueue := compensation.New()
	successEngine := workflow.NewWithCompensationQueue(successQueue)
	if err := successEngine.Create("recovery-ok"); err != nil {
		t.Fatalf("create successful run: %v", err)
	}
	successSteps := []workflow.Step{
		{Name: "prepare-delivery-space", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "unused-cleanup", Name: "cleanup-delivery-space"}},
		{Name: "reserve-compute", Run: func(context.Context) error { return nil }, CompensationAction: &compensation.Action{ID: "unused-release", Name: "release-capacity"}},
		{Name: "generate-vehicle-event-manifest", Run: func(context.Context) error { return nil }},
	}
	if err := successEngine.Execute(ctx, "recovery-ok", successSteps); err != nil {
		t.Fatalf("successful workflow failed: %v", err)
	}
	successRun, _ := successEngine.Get("recovery-ok")
	if successRun.Status != workflow.Succeeded {
		t.Fatalf("successful workflow has status %s", successRun.Status)
	}
	for _, id := range []string{"unused-cleanup", "unused-release"} {
		if action, exists := successQueue.Get(id); exists {
			t.Fatalf("successful workflow queued compensation %q: %+v", id, action)
		}
	}
}

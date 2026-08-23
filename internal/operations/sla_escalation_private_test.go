package operations_test

import (
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/incident"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/operations"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/sla"
)

func TestSLABreachEscalationRollsBackIncidentOnTaskConflict(t *testing.T) {
	now := time.Date(2026, time.August, 24, 8, 0, 0, 0, time.UTC)
	breached := evaluateObjective(t, now, "ai-serving", false)
	incidents := incident.New()
	board := operations.New()
	taskID := operations.BreachTaskID(breached.ObjectiveID)
	incidentID := operations.BreachIncidentID(breached.ObjectiveID)

	if err := board.Create(operations.Task{ID: taskID, AssetID: "conflicting-registration", DueAt: now.Add(time.Hour)}); err != nil {
		t.Fatalf("create deterministic task conflict: %v", err)
	}
	if err := board.EscalateBreach(breached, incidents, now.Add(2*time.Hour)); err == nil {
		t.Fatal("breach escalation succeeded despite the occupied task registration")
	}
	if orphan, ok := incidents.Get(incidentID); ok {
		t.Fatalf("failed escalation left an open incident: %+v", orphan)
	}

	if err := board.RemoveQueued(taskID); err != nil {
		t.Fatalf("clear task conflict: %v", err)
	}
	if err := board.EscalateBreach(breached, incidents, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("retry breach escalation: %v", err)
	}
	opened, ok := incidents.Get(incidentID)
	if !ok || opened.Status != incident.Open {
		t.Fatalf("retry did not publish one open incident: %+v, found=%v", opened, ok)
	}
	queued, ok := board.Get(taskID)
	if !ok || queued.State != operations.Queued || queued.AssetID != breached.ObjectiveID {
		t.Fatalf("retry did not publish one queued breach task: %+v, found=%v", queued, ok)
	}
	if err := board.Assign(taskID, "on-call", queued.Version); err != nil {
		t.Fatalf("assign breach task after retry: %v", err)
	}
	assigned, _ := board.Get(taskID)
	if err := board.Start(taskID, assigned.Version); err != nil {
		t.Fatalf("start breach task after retry: %v", err)
	}
	inProgress, _ := board.Get(taskID)
	if err := board.Complete(taskID, inProgress.Version); err != nil {
		t.Fatalf("complete breach task after retry: %v", err)
	}

	healthy := evaluateObjective(t, now, "healthy-service", true)
	if err := board.EscalateBreach(healthy, incidents, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("non-breached evaluation returned an error: %v", err)
	}
	if item, ok := incidents.Get(operations.BreachIncidentID(healthy.ObjectiveID)); ok {
		t.Fatalf("non-breached evaluation created an incident: %+v", item)
	}
	if task, ok := board.Get(operations.BreachTaskID(healthy.ObjectiveID)); ok {
		t.Fatalf("non-breached evaluation created a task: %+v", task)
	}
}

func evaluateObjective(t *testing.T, now time.Time, id string, success bool) sla.Evaluation {
	t.Helper()
	registry := sla.New()
	objective := sla.Objective{
		ID: id, Service: id, TargetPermille: 900, Window: time.Hour,
		MaxLatency: time.Second, EffectiveAt: now.Add(-2 * time.Hour),
		ExpiresAt: now.Add(2 * time.Hour), Version: 1, Active: true,
	}
	if err := registry.Put(objective); err != nil {
		t.Fatalf("put SLA objective: %v", err)
	}
	if err := registry.Record(sla.Sample{ObjectiveID: id, At: now.Add(-time.Minute), Success: success, Latency: 10 * time.Millisecond}); err != nil {
		t.Fatalf("record SLA sample: %v", err)
	}
	evaluation, err := registry.Evaluate(id, now)
	if err != nil {
		t.Fatalf("evaluate SLA objective: %v", err)
	}
	return evaluation
}

package operations

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/incident"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/sla"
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

func BreachIncidentID(objectiveID string) string { return "sla-incident:" + objectiveID }
func BreachTaskID(objectiveID string) string     { return "sla-task:" + objectiveID }

func (b *Board) EscalateBreach(e sla.Evaluation, incidents *incident.Store, dueAt time.Time) error {
	if !e.Breached {
		return nil
	}
	if incidents == nil || e.ObjectiveID == "" || len(e.Reasons) == 0 || dueAt.IsZero() {
		return errors.New("breach escalation details required")
	}

	incidentID := BreachIncidentID(e.ObjectiveID)
	taskID := BreachTaskID(e.ObjectiveID)
	owner := taskID + ":registration"
	if err := incidents.OpenEscalation(incidentID, strings.Join(e.Reasons, "; "), owner); err != nil {
		return fmt.Errorf("open breach incident: %w", err)
	}
	if err := b.Create(Task{ID: taskID, AssetID: e.ObjectiveID, DueAt: dueAt}); err != nil {
		return fmt.Errorf("create breach task: %w", err)
	}
	return nil
}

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

func (b *Board) RemoveQueued(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	t, ok := b.tasks[id]
	if !ok {
		return errors.New("task missing")
	}
	if t.State != Queued {
		return errors.New("task is not queued")
	}
	delete(b.tasks, id)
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

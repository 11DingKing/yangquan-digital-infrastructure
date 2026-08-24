package compensation

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCompensation(t *testing.T) {
	q := New()
	if q.Add(Action{ID: "a", WorkflowID: "w", Name: "release"}) != nil {
		t.Fatal("add")
	}
	items := q.Claim(1, time.Now().Add(time.Second))
	if len(items) != 1 {
		t.Fatal(items)
	}
	if q.Finish("a", items[0].Version, nil) != nil {
		t.Fatal("finish")
	}
	a, _ := q.Get("a")
	if a.State != Succeeded {
		t.Fatal(a)
	}
}
func TestCompensationFailure(t *testing.T) {
	q := New()
	_ = q.Add(Action{ID: "a", WorkflowID: "w", Name: "release", MaxAttempts: 1})
	if e := q.Run(context.Background(), func(context.Context, Action) error { return errors.New("down") }); e != nil {
		t.Fatal(e)
	}
	if len(q.Failures()) != 1 {
		t.Fatal("failure")
	}
}

func TestAddBatchAtomicAllOrNothing(t *testing.T) {
	q := New()
	// "b" already exists, so registering the batch must fail wholesale and
	// leave "a" behind as a leaked half batch.
	_ = q.Add(Action{ID: "b", WorkflowID: "w", Name: "vacate"})
	batch := []Action{
		{ID: "a", WorkflowID: "w", Name: "release"},
		{ID: "b", WorkflowID: "w", Name: "vacate"},
		{ID: "c", WorkflowID: "w", Name: "discard"},
	}
	if err := q.AddBatch(batch); err == nil {
		t.Fatal("expected collision error")
	}
	if a, ok := q.Get("a"); ok {
		t.Fatalf("partial action leaked: %+v", a)
	}
	if a, ok := q.Get("c"); ok {
		t.Fatalf("partial action leaked: %+v", a)
	}
}

func TestAddBatchEmpty(t *testing.T) {
	if err := New().AddBatch(nil); err != nil {
		t.Fatalf("empty batch must be a no-op; got %v", err)
	}
}

func TestAddBatchFull(t *testing.T) {
	q := New()
	batch := []Action{
		{ID: "a", WorkflowID: "w", Name: "release"},
		{ID: "b", WorkflowID: "w", Name: "vacate"},
	}
	if err := q.AddBatch(batch); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"a", "b"} {
		a, ok := q.Get(want)
		if !ok || a.State != Pending || a.Version != 1 {
			t.Fatalf("bad action %s: %+v", want, a)
		}
	}
}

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

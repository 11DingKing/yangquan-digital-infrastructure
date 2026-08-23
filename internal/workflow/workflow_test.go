package workflow

import (
	"context"
	"errors"
	"testing"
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

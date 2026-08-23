package quality

import (
	"context"
	"errors"
	"testing"
)

func TestCleanPayload(t *testing.T) {
	r, e := Checker{MinScore: 70}.Check(context.Background(), "vehicle-event")
	if e != nil || r.Status != "passed" || r.Score != 100 || r.Valid() != nil {
		t.Fatal(r, e)
	}
}
func TestSensitivePayload(t *testing.T) {
	r, e := Checker{MinScore: 70}.Check(context.Background(), "secret vehicle")
	if e != nil || r.Status != "rejected" || r.Valid() == nil {
		t.Fatal(r, e)
	}
}
func TestEmptyPayload(t *testing.T) {
	r, e := Checker{MinScore: 70}.Check(context.Background(), " ")
	if e != nil || r.Status != "rejected" || len(r.Issues) != 1 {
		t.Fatal(r, e)
	}
}
func TestCancelled(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	c()
	_, e := Checker{}.Check(ctx, "x")
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestLargePayload(t *testing.T) {
	r, e := Checker{MinScore: 70}.Check(context.Background(), string(make([]byte, 1<<20+1)))
	if e != nil || r.Score != 20 {
		t.Fatal(r, e)
	}
}

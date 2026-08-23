package recovery

import (
	"context"
	"testing"
	"time"
)

func TestCheckpoint(t *testing.T) {
	s := New()
	c := Checkpoint{JobID: "j", State: "running", SavedAt: time.Now()}
	if e := s.Save(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	got, ok := s.Load("j")
	if !ok || got.State != "running" {
		t.Fatal(got, ok)
	}
	if s.Expired("j", time.Hour) {
		t.Fatal("expired")
	}
}
func TestCheckpointValidation(t *testing.T) {
	s := New()
	if s.Save(context.Background(), Checkpoint{}) == nil {
		t.Fatal("invalid")
	}
	ctx, c := context.WithCancel(context.Background())
	c()
	if s.Save(ctx, Checkpoint{JobID: "j", State: "x"}) == nil {
		t.Fatal("cancel ignored")
	}
}
func TestExpired(t *testing.T) {
	s := New()
	if !s.Expired("none", time.Hour) {
		t.Fatal("missing not expired")
	}
	_ = time.Now()
}

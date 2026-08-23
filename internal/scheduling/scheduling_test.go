package scheduling

import (
	"testing"
	"time"
)

func TestSchedulingLifecycle(t *testing.T) {
	now := time.Now()
	s := New()
	s.clock = func() time.Time { return now }
	if s.AddWindow(Window{PoolID: "p", StartsAt: now, EndsAt: now.Add(2 * time.Hour), Capacity: 10}) != nil {
		t.Fatal("window")
	}
	r := Request{ID: "r", PoolID: "p", JobID: "j", Units: 4, StartsAt: now.Add(time.Minute), EndsAt: now.Add(time.Hour)}
	if s.Submit(r) != nil {
		t.Fatal("submit")
	}
	reserved, e := s.Reserve("r", 1)
	if e != nil {
		t.Fatal(e)
	}
	dispatched, e := s.Dispatch("r", reserved.Version)
	if e != nil {
		t.Fatal(e)
	}
	released, e := s.Release("r", dispatched.Version)
	if e != nil || released.State != Released {
		t.Fatal(released, e)
	}
}
func TestSchedulingCapacity(t *testing.T) {
	now := time.Now()
	s := New()
	s.clock = func() time.Time { return now }
	_ = s.AddWindow(Window{PoolID: "p", StartsAt: now, EndsAt: now.Add(time.Hour), Capacity: 5})
	for _, r := range []Request{{ID: "a", PoolID: "p", JobID: "a", Units: 4, StartsAt: now.Add(time.Minute), EndsAt: now.Add(30 * time.Minute)}, {ID: "b", PoolID: "p", JobID: "b", Units: 2, StartsAt: now.Add(2 * time.Minute), EndsAt: now.Add(20 * time.Minute)}} {
		if s.Submit(r) != nil {
			t.Fatal("submit")
		}
	}
	if _, e := s.Reserve("a", 1); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Reserve("b", 1); e == nil {
		t.Fatal("overbook")
	}
}
func TestSchedulingQueueAndExpiry(t *testing.T) {
	now := time.Now()
	s := New()
	s.clock = func() time.Time { return now }
	_ = s.AddWindow(Window{PoolID: "p", StartsAt: now, EndsAt: now.Add(time.Hour), Capacity: 5})
	for _, r := range []Request{{ID: "a", PoolID: "p", JobID: "a", Units: 1, Priority: 1, StartsAt: now.Add(time.Minute), EndsAt: now.Add(time.Minute * 10)}, {ID: "b", PoolID: "p", JobID: "b", Units: 1, Priority: 9, StartsAt: now.Add(time.Minute), EndsAt: now.Add(time.Minute * 10)}} {
		_ = s.Submit(r)
	}
	if q := s.Queue("p"); q[0].ID != "b" {
		t.Fatal(q)
	}
	if len(s.Expire(now.Add(2*time.Minute))) != 2 {
		t.Fatal("expire")
	}
}
func TestSchedulingValidation(t *testing.T) {
	s := New()
	if s.AddWindow(Window{}) == nil || s.Submit(Request{}) == nil {
		t.Fatal("invalid")
	}
}

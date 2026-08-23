package incident

import "testing"

func TestIncidentFlow(t *testing.T) {
	s := New()
	if s.Open("i", "capacity alert") != nil {
		t.Fatal("open")
	}
	for _, to := range []Status{Investigating, Resolved, Closed} {
		if s.Move("i", to) != nil {
			t.Fatal(to)
		}
	}
	i, ok := s.Get("i")
	if !ok || i.Status != Closed {
		t.Fatal(i, ok)
	}
}
func TestIncidentTransitions(t *testing.T) {
	s := New()
	_ = s.Open("i", "x")
	if s.Move("i", Closed) == nil || s.Move("missing", Open) == nil {
		t.Fatal("invalid")
	}
}

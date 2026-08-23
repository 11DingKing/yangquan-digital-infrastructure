package scenario

import (
	"testing"
	"time"
)

func TestSequence(t *testing.T) {
	s := New()
	e := Event{AssetID: "a", VehicleID: "v", Sequence: 1, ObservedAt: time.Now()}
	if err := s.Accept(e); err != nil {
		t.Fatal(err)
	}
	if s.Accept(e) == nil {
		t.Fatal("duplicate accepted")
	}
	e.Sequence = 2
	if s.Accept(e) != nil {
		t.Fatal("advance")
	}
}
func TestTimeRequired(t *testing.T) {
	s := New()
	if s.Accept(Event{AssetID: "a", VehicleID: "v", Sequence: 1}) == nil {
		t.Fatal("time missing")
	}
}

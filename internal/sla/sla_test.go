package sla

import (
	"testing"
	"time"
)

func TestSLA(t *testing.T) {
	now := time.Now()
	r := New()
	o := Objective{ID: "api", Service: "delivery", TargetPermille: 900, Window: time.Hour, MaxLatency: time.Second, EffectiveAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), Version: 1, Active: true}
	if r.Put(o) != nil {
		t.Fatal("put")
	}
	for _, s := range []Sample{{"api", now.Add(-time.Minute), true, time.Millisecond}, {"api", now.Add(-time.Minute), false, 2 * time.Second}} {
		if r.Record(s) != nil {
			t.Fatal("record")
		}
	}
	e, err := r.Evaluate("api", now)
	if err != nil || !e.Breached || e.AvailabilityPermille != 500 {
		t.Fatal(e, err)
	}
	if len(r.Services()) != 1 {
		t.Fatal("services")
	}
}
func TestSLAValidation(t *testing.T) {
	r := New()
	if r.Put(Objective{}) == nil {
		t.Fatal("invalid")
	}
	if _, e := r.Evaluate("missing", time.Now()); e == nil {
		t.Fatal("missing")
	}
}

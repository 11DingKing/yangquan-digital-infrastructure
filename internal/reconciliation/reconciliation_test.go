package reconciliation

import (
	"context"
	"testing"
	"time"
)

func TestReconciliation(t *testing.T) {
	now := time.Now()
	e := New()
	e.clock = func() time.Time { return now }
	expected := []Record{{Key: "a", Expected: 10}, {Key: "b", Expected: 20}, {Key: "c", Expected: 30}}
	actual := []Record{{Key: "a", Actual: 10, UpdatedAt: now}, {Key: "b", Actual: 25, UpdatedAt: now}, {Key: "d", Actual: 2, UpdatedAt: now}}
	r, err := e.Compare(context.Background(), "r", expected, actual, time.Hour)
	if err != nil || r.Matched != 1 || len(r.Differences) != 3 {
		t.Fatal(r, err)
	}
	d, err := e.Resolve("r", "b", "meter corrected", 1)
	if err != nil || !d.Resolved || len(e.Unresolved("r")) != 2 {
		t.Fatal(d, err)
	}
}
func TestReconciliationValidation(t *testing.T) {
	e := New()
	if _, err := e.Compare(context.Background(), "", nil, nil, time.Hour); err == nil {
		t.Fatal("id")
	}
	if _, err := e.Compare(context.Background(), "r", []Record{{Key: "a"}, {Key: "a"}}, nil, time.Hour); err == nil {
		t.Fatal("duplicate")
	}
}

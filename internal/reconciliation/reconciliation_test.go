package reconciliation

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// cancellableCtx returns nil until its Err method has been called checks times,
// then reports the context as cancelled. This deterministically cancels a scan
// partway through without racing the scheduler.
type cancellableCtx struct {
	context.Context
	checks int32
}

func (c *cancellableCtx) Err() error {
	if atomic.AddInt32(&c.checks, -1) < 0 {
		return context.Canceled
	}
	return nil
}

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
func TestCancelledScanHidesReportAndAllowsRetry(t *testing.T) {
	e := New()
	expected := []Record{{Key: "a", Expected: 1}, {Key: "b", Expected: 2}, {Key: "c", Expected: 3}}
	actual := []Record{{Key: "a", Actual: 1, UpdatedAt: time.Now()}, {Key: "b", Actual: 2, UpdatedAt: time.Now()}, {Key: "c", Actual: 3, UpdatedAt: time.Now()}}
	// Cancel after the pre-scan Err() call: a fresh check per loop key plus the
	// entry check means cancelling on the 2nd loop check leaves the scan mid-way.
	ctx := &cancellableCtx{Context: context.Background(), checks: 2}
	if _, err := e.Compare(ctx, "r", expected, actual, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancelled, got %v", err)
	}
	if _, ok := e.Get("r"); ok {
		t.Fatal("unfinished report must not be visible after cancellation")
	}
	// The cancelled id must be reusable by a fresh, complete scan.
	r, err := e.Compare(context.Background(), "r", expected, actual, time.Hour)
	if err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if len(r.Differences) != 0 || r.Matched != 3 {
		t.Fatalf("retry report mismatched: %+v", r)
	}
}
func TestCompleteScanPreservesDifferences(t *testing.T) {
	e := New()
	now := time.Now()
	expected := []Record{{Key: "a", Expected: 10}, {Key: "b", Expected: 20}}
	actual := []Record{{Key: "a", Actual: 10, UpdatedAt: now}, {Key: "z", Actual: 5, UpdatedAt: now}}
	r, err := e.Compare(context.Background(), "r", expected, actual, time.Hour)
	if err != nil || len(r.Differences) != 2 {
		t.Fatal(r, err)
	}
	// A complete, non-cancelled report stays visible and resolvable.
	if _, ok := e.Get("r"); !ok {
		t.Fatal("completed report must be visible")
	}
	if _, err := e.Resolve("r", "b", "found", 1); err != nil {
		t.Fatal(err)
	}
	if len(e.Unresolved("r")) != 1 {
		t.Fatal("unresolved count")
	}
}

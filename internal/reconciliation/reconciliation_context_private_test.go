package reconciliation

import (
	"context"
	"errors"
	"testing"
	"time"
)

type cancelOnErrContext struct {
	calls    int
	cancelAt int
}

func (c *cancelOnErrContext) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *cancelOnErrContext) Done() <-chan struct{}       { return nil }
func (c *cancelOnErrContext) Err() error {
	c.calls++
	if c.calls >= c.cancelAt {
		return context.Canceled
	}
	return nil
}
func (c *cancelOnErrContext) Value(any) any { return nil }

func TestCancelledReconciliationDoesNotPublishReport(t *testing.T) {
	now := time.Date(2026, time.January, 3, 4, 5, 6, 0, time.UTC)
	e := New()
	e.clock = func() time.Time { return now }
	expected := []Record{
		{Key: "meter-a", Expected: 10, UpdatedAt: now},
		{Key: "meter-b", Expected: 20, UpdatedAt: now},
		{Key: "meter-c", Expected: 30, UpdatedAt: now},
	}
	actual := []Record{
		{Key: "meter-a", Actual: 11, UpdatedAt: now},
		{Key: "meter-b", Actual: 20, UpdatedAt: now},
		{Key: "meter-c", Actual: 35, UpdatedAt: now},
	}

	ctx := &cancelOnErrContext{cancelAt: 2}
	if _, err := e.Compare(ctx, "report-42", expected, actual, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled comparison error = %v", err)
	}
	if _, ok := e.Get("report-42"); ok {
		t.Fatal("cancelled comparison published a report")
	}

	report, err := e.Compare(context.Background(), "report-42", expected, actual, time.Hour)
	if err != nil {
		t.Fatalf("retry comparison: %v", err)
	}
	if report.Scanned != 3 || report.Matched != 1 || len(report.Differences) != 2 {
		t.Fatalf("retry report = %+v", report)
	}
	if _, err := e.Resolve("report-42", "meter-a", "meter recalibrated", 1); err != nil {
		t.Fatalf("resolve difference: %v", err)
	}
	if unresolved := e.Unresolved("report-42"); len(unresolved) != 1 || unresolved[0].Key != "meter-c" {
		t.Fatalf("unresolved differences = %+v", unresolved)
	}
}

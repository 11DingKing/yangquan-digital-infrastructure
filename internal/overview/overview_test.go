package overview

import (
	"testing"
	"time"
)

func TestSnapshot(t *testing.T) {
	now := time.Now()
	c := New()
	_ = c.RecordAsset(AssetMetric{AssetID: "a", State: "published", Rows: 10, QualityScore: 80, UpdatedAt: now})
	_ = c.RecordPool(PoolMetric{PoolID: "p", State: "ready", Capacity: 100, Used: 95, UpdatedAt: now})
	_ = c.RecordJob(JobMetric{JobID: "j", State: "failed", Units: 5, UpdatedAt: now})
	s := c.Snapshot()
	if s.Assets != 1 || s.Available != 5 || s.FailedJobs != 1 || len(s.Warnings) < 2 {
		t.Fatal(s)
	}
}
func TestOverviewValidation(t *testing.T) {
	c := New()
	if c.RecordAsset(AssetMetric{}) == nil || c.RecordPool(PoolMetric{}) == nil || c.RecordJob(JobMetric{}) == nil {
		t.Fatal("invalid")
	}
}

package overview

import (
	"errors"
	"sort"
	"sync"
	"time"
)

type AssetMetric struct {
	AssetID, Classification, State string
	Rows                           int64
	QualityScore                   int
	UpdatedAt                      time.Time
}

type PoolMetric struct {
	PoolID, State  string
	Capacity, Used int64
	UpdatedAt      time.Time
}

type JobMetric struct {
	JobID, State string
	Units        int64
	StartedAt    *time.Time
	FinishedAt   *time.Time
	UpdatedAt    time.Time
}

type Snapshot struct {
	Assets, PublishedAssets, QuarantinedAssets int
	Rows                                       int64
	AverageQuality                             int
	Pools, ReadyPools                          int
	Capacity, Used, Available                  int64
	Jobs, RunningJobs, FailedJobs              int
	RequestedUnits                             int64
	GeneratedAt                                time.Time
	Warnings                                   []string
}

type Collector struct {
	mu     sync.RWMutex
	assets map[string]AssetMetric
	pools  map[string]PoolMetric
	jobs   map[string]JobMetric
	clock  func() time.Time
}

func New() *Collector {
	return &Collector{
		assets: make(map[string]AssetMetric), pools: make(map[string]PoolMetric),
		jobs: make(map[string]JobMetric), clock: time.Now,
	}
}

func (c *Collector) RecordAsset(metric AssetMetric) error {
	if metric.AssetID == "" || metric.Rows < 0 || metric.QualityScore < 0 || metric.QualityScore > 100 {
		return errors.New("invalid asset metric")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.assets[metric.AssetID]; ok && old.UpdatedAt.After(metric.UpdatedAt) {
		return errors.New("stale asset metric")
	}
	c.assets[metric.AssetID] = metric
	return nil
}

func (c *Collector) RecordPool(metric PoolMetric) error {
	if metric.PoolID == "" || metric.Capacity <= 0 || metric.Used < 0 || metric.Used > metric.Capacity {
		return errors.New("invalid pool metric")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.pools[metric.PoolID]; ok && old.UpdatedAt.After(metric.UpdatedAt) {
		return errors.New("stale pool metric")
	}
	c.pools[metric.PoolID] = metric
	return nil
}

func (c *Collector) RecordJob(metric JobMetric) error {
	if metric.JobID == "" || metric.Units <= 0 {
		return errors.New("invalid job metric")
	}
	if metric.FinishedAt != nil && metric.StartedAt != nil && metric.FinishedAt.Before(*metric.StartedAt) {
		return errors.New("job finish precedes start")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.jobs[metric.JobID]; ok && old.UpdatedAt.After(metric.UpdatedAt) {
		return errors.New("stale job metric")
	}
	c.jobs[metric.JobID] = metric
	return nil
}

func (c *Collector) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := Snapshot{GeneratedAt: c.clock().UTC()}
	qualityTotal := 0
	for _, metric := range c.assets {
		result.Assets++
		result.Rows += metric.Rows
		qualityTotal += metric.QualityScore
		if metric.State == "published" {
			result.PublishedAssets++
		}
		if metric.State == "quarantined" {
			result.QuarantinedAssets++
		}
	}
	if result.Assets > 0 {
		result.AverageQuality = qualityTotal / result.Assets
	}
	for _, metric := range c.pools {
		result.Pools++
		result.Capacity += metric.Capacity
		result.Used += metric.Used
		if metric.State == "ready" {
			result.ReadyPools++
		}
	}
	result.Available = result.Capacity - result.Used
	for _, metric := range c.jobs {
		result.Jobs++
		result.RequestedUnits += metric.Units
		switch metric.State {
		case "running":
			result.RunningJobs++
		case "failed":
			result.FailedJobs++
		}
	}
	if result.Pools > 0 && result.Available*10 < result.Capacity {
		result.Warnings = append(result.Warnings, "compute capacity is below ten percent")
	}
	if result.Assets > 0 && result.AverageQuality < 70 {
		result.Warnings = append(result.Warnings, "average data quality is below policy")
	}
	if result.Jobs > 0 && result.FailedJobs*5 > result.Jobs {
		result.Warnings = append(result.Warnings, "job failure ratio exceeds twenty percent")
	}
	sort.Strings(result.Warnings)
	return result
}

func (c *Collector) RemoveBefore(before time.Time) (assets, pools, jobs int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, metric := range c.assets {
		if metric.UpdatedAt.Before(before) {
			delete(c.assets, id)
			assets++
		}
	}
	for id, metric := range c.pools {
		if metric.UpdatedAt.Before(before) {
			delete(c.pools, id)
			pools++
		}
	}
	for id, metric := range c.jobs {
		if metric.UpdatedAt.Before(before) {
			delete(c.jobs, id)
			jobs++
		}
	}
	return assets, pools, jobs
}

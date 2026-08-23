package reconciliation

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Kind string

const (
	Missing    Kind = "missing"
	Unexpected Kind = "unexpected"
	Mismatch   Kind = "mismatch"
	Stale      Kind = "stale"
)

type Record struct {
	Key              string
	Expected, Actual int64
	UpdatedAt        time.Time
}
type Difference struct {
	Key                     string
	Kind                    Kind
	Expected, Actual, Delta int64
	DetectedAt              time.Time
	Resolved                bool
	Resolution              string
	Version                 int
}
type Report struct {
	ID                    string
	Differences           []Difference
	StartedAt, FinishedAt time.Time
	Scanned, Matched      int
}
type Engine struct {
	mu      sync.RWMutex
	reports map[string]Report
	clock   func() time.Time
}

func New() *Engine { return &Engine{reports: make(map[string]Report), clock: time.Now} }
func (e *Engine) Compare(ctx context.Context, id string, expected, actual []Record, staleAfter time.Duration) (Report, error) {
	if id == "" {
		return Report{}, errors.New("report id required")
	}
	if staleAfter <= 0 {
		return Report{}, errors.New("stale duration must be positive")
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	e.mu.Lock()
	if _, ok := e.reports[id]; ok {
		e.mu.Unlock()
		return Report{}, errors.New("report exists")
	}
	e.mu.Unlock()
	started := e.clock().UTC()
	left, err := index(expected)
	if err != nil {
		return Report{}, fmt.Errorf("expected records: %w", err)
	}
	right, err := index(actual)
	if err != nil {
		return Report{}, fmt.Errorf("actual records: %w", err)
	}
	keys := make(map[string]struct{}, len(left)+len(right))
	for key := range left {
		keys[key] = struct{}{}
	}
	for key := range right {
		keys[key] = struct{}{}
	}
	differences := make([]Difference, 0)
	matched := 0
	provisional := Report{
		ID:        id,
		StartedAt: started,
		Scanned:   len(keys),
	}
	e.mu.Lock()
	e.reports[id] = cloneReport(provisional)
	e.mu.Unlock()
	// Roll back the reservation if the scan never commits (e.g. cancelled),
	// so an unfinished report stays invisible and the id can be reused.
	var committed bool
	defer func() {
		if committed {
			return
		}
		e.mu.Lock()
		delete(e.reports, id)
		e.mu.Unlock()
	}()
	for key := range keys {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		want, wok := left[key]
		got, gok := right[key]
		d := Difference{Key: key, DetectedAt: e.clock().UTC(), Version: 1}
		switch {
		case wok && !gok:
			d.Kind = Missing
			d.Expected = want.Expected
			d.Delta = -want.Expected
		case !wok && gok:
			d.Kind = Unexpected
			d.Actual = got.Actual
			d.Delta = got.Actual
		case want.Expected != got.Actual:
			d.Kind = Mismatch
			d.Expected = want.Expected
			d.Actual = got.Actual
			d.Delta = got.Actual - want.Expected
		case e.clock().Sub(got.UpdatedAt) > staleAfter:
			d.Kind = Stale
			d.Expected = want.Expected
			d.Actual = got.Actual
		default:
			matched++
			continue
		}
		differences = append(differences, d)
	}
	sort.Slice(differences, func(i, j int) bool { return differences[i].Key < differences[j].Key })
	report := Report{ID: id, Differences: differences, StartedAt: started, FinishedAt: e.clock().UTC(), Scanned: len(keys), Matched: matched}
	e.mu.Lock()
	e.reports[id] = cloneReport(report)
	e.mu.Unlock()
	committed = true
	return report, nil
}
func (e *Engine) Get(id string) (Report, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	r, ok := e.reports[id]
	return cloneReport(r), ok
}
func (e *Engine) Resolve(reportID, key, resolution string, version int) (Difference, error) {
	if resolution == "" {
		return Difference{}, errors.New("resolution required")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.reports[reportID]
	if !ok {
		return Difference{}, errors.New("report missing")
	}
	for i, d := range r.Differences {
		if d.Key != key {
			continue
		}
		if d.Version != version || d.Resolved {
			return Difference{}, errors.New("difference conflict")
		}
		d.Resolved = true
		d.Resolution = resolution
		d.Version++
		r.Differences[i] = d
		e.reports[reportID] = r
		return d, nil
	}
	return Difference{}, errors.New("difference missing")
}
func (e *Engine) Unresolved(reportID string) []Difference {
	r, ok := e.Get(reportID)
	if !ok {
		return nil
	}
	out := []Difference{}
	for _, d := range r.Differences {
		if !d.Resolved {
			out = append(out, d)
		}
	}
	return out
}
func index(records []Record) (map[string]Record, error) {
	out := make(map[string]Record, len(records))
	for _, r := range records {
		if r.Key == "" {
			return nil, errors.New("record key required")
		}
		if _, ok := out[r.Key]; ok {
			return nil, fmt.Errorf("duplicate key %s", r.Key)
		}
		out[r.Key] = r
	}
	return out, nil
}
func cloneReport(r Report) Report {
	r.Differences = append([]Difference(nil), r.Differences...)
	return r
}

package sla

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Objective struct {
	ID, Service            string
	TargetPermille         int64
	Window                 time.Duration
	MaxLatency             time.Duration
	EffectiveAt, ExpiresAt time.Time
	Version                int
	Active                 bool
}
type Sample struct {
	ObjectiveID string
	At          time.Time
	Success     bool
	Latency     time.Duration
}
type Evaluation struct {
	ObjectiveID                           string
	From, To                              time.Time
	Total, Successful, WithinLatency      int
	AvailabilityPermille, LatencyPermille int64
	Breached                              bool
	Reasons                               []string
}
type Registry struct {
	mu         sync.RWMutex
	objectives map[string]Objective
	samples    map[string][]Sample
}

func New() *Registry {
	return &Registry{objectives: make(map[string]Objective), samples: make(map[string][]Sample)}
}
func (r *Registry) Put(o Objective) error {
	if o.ID == "" || o.Service == "" || o.TargetPermille <= 0 || o.TargetPermille > 1000 || o.Window <= 0 || o.MaxLatency <= 0 {
		return errors.New("invalid objective")
	}
	if !o.ExpiresAt.After(o.EffectiveAt) {
		return errors.New("invalid effective period")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.objectives[o.ID]; ok && o.Version != old.Version+1 {
		return errors.New("objective version conflict")
	}
	if _, ok := r.objectives[o.ID]; !ok && o.Version != 1 {
		return errors.New("first objective version must be one")
	}
	r.objectives[o.ID] = o
	return nil
}
func (r *Registry) Record(s Sample) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	o, ok := r.objectives[s.ObjectiveID]
	if !ok {
		return errors.New("objective missing")
	}
	if s.At.Before(o.EffectiveAt) || !s.At.Before(o.ExpiresAt) {
		return errors.New("sample outside objective period")
	}
	if s.Latency < 0 {
		return errors.New("negative latency")
	}
	r.samples[s.ObjectiveID] = append(r.samples[s.ObjectiveID], s)
	return nil
}
func (r *Registry) Evaluate(id string, at time.Time) (Evaluation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	o, ok := r.objectives[id]
	if !ok {
		return Evaluation{}, errors.New("objective missing")
	}
	from := at.Add(-o.Window)
	e := Evaluation{ObjectiveID: id, From: from, To: at}
	for _, s := range r.samples[id] {
		if s.At.Before(from) || !s.At.Before(at) {
			continue
		}
		e.Total++
		if s.Success {
			e.Successful++
		}
		if s.Success && s.Latency <= o.MaxLatency {
			e.WithinLatency++
		}
	}
	if e.Total == 0 {
		return e, errors.New("no samples in window")
	}
	e.AvailabilityPermille = int64(e.Successful) * 1000 / int64(e.Total)
	e.LatencyPermille = int64(e.WithinLatency) * 1000 / int64(e.Total)
	if e.AvailabilityPermille < o.TargetPermille {
		e.Breached = true
		e.Reasons = append(e.Reasons, fmt.Sprintf("availability %d below %d", e.AvailabilityPermille, o.TargetPermille))
	}
	if e.LatencyPermille < o.TargetPermille {
		e.Breached = true
		e.Reasons = append(e.Reasons, fmt.Sprintf("latency compliance %d below %d", e.LatencyPermille, o.TargetPermille))
	}
	return e, nil
}
func (r *Registry) Prune(before time.Time) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := 0
	for id, samples := range r.samples {
		kept := samples[:0]
		for _, s := range samples {
			if s.At.Before(before) {
				removed++
				continue
			}
			kept = append(kept, s)
		}
		r.samples[id] = append([]Sample(nil), kept...)
	}
	return removed
}
func (r *Registry) Services() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	set := map[string]bool{}
	for _, o := range r.objectives {
		if o.Active {
			set[o.Service] = true
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

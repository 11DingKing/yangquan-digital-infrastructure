package scheduling

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type State string

const (
	Waiting    State = "waiting"
	Reserved   State = "reserved"
	Dispatched State = "dispatched"
	Released   State = "released"
	Missed     State = "missed"
)

type Request struct {
	ID, PoolID, JobID    string
	Units                int64
	Priority             int
	StartsAt, EndsAt     time.Time
	State                State
	Version              int
	CreatedAt, UpdatedAt time.Time
}
type Window struct {
	PoolID           string
	StartsAt, EndsAt time.Time
	Capacity         int64
}
type Scheduler struct {
	mu       sync.Mutex
	requests map[string]Request
	windows  map[string][]Window
	clock    func() time.Time
}

func New() *Scheduler {
	return &Scheduler{requests: make(map[string]Request), windows: make(map[string][]Window), clock: time.Now}
}
func (s *Scheduler) AddWindow(w Window) error {
	if w.PoolID == "" || w.Capacity <= 0 || !w.EndsAt.After(w.StartsAt) {
		return errors.New("invalid capacity window")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, old := range s.windows[w.PoolID] {
		if overlaps(w.StartsAt, w.EndsAt, old.StartsAt, old.EndsAt) && old.Capacity != w.Capacity {
			return errors.New("conflicting capacity windows")
		}
	}
	s.windows[w.PoolID] = append(s.windows[w.PoolID], w)
	sort.Slice(s.windows[w.PoolID], func(i, j int) bool { return s.windows[w.PoolID][i].StartsAt.Before(s.windows[w.PoolID][j].StartsAt) })
	return nil
}
func (s *Scheduler) Submit(r Request) error {
	if r.ID == "" || r.PoolID == "" || r.JobID == "" || r.Units <= 0 || !r.EndsAt.After(r.StartsAt) {
		return errors.New("invalid scheduling request")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.requests[r.ID]; ok {
		return errors.New("request exists")
	}
	if !s.coveredLocked(r) {
		return errors.New("no capacity window covers request")
	}
	now := s.clock().UTC()
	r.State = Waiting
	r.Version = 1
	r.CreatedAt = now
	r.UpdatedAt = now
	s.requests[r.ID] = r
	return nil
}
func (s *Scheduler) Reserve(id string, expectedVersion int) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return Request{}, errors.New("request missing")
	}
	if r.State != Waiting || r.Version != expectedVersion {
		return Request{}, errors.New("request conflict")
	}
	if s.clock().After(r.StartsAt) {
		r.State = Missed
		r.Version++
		r.UpdatedAt = s.clock().UTC()
		s.requests[id] = r
		return r, errors.New("reservation window missed")
	}
	used := int64(0)
	for _, other := range s.requests {
		if other.ID == r.ID || other.PoolID != r.PoolID {
			continue
		}
		if other.State != Reserved && other.State != Dispatched {
			continue
		}
		if overlaps(r.StartsAt, r.EndsAt, other.StartsAt, other.EndsAt) {
			used += other.Units
		}
	}
	capacity := s.capacityLocked(r.PoolID, r.StartsAt, r.EndsAt)
	if capacity-used < r.Units {
		return Request{}, fmt.Errorf("only %d units available", capacity-used)
	}
	r.State = Reserved
	r.Version++
	r.UpdatedAt = s.clock().UTC()
	s.requests[id] = r
	return r, nil
}
func (s *Scheduler) Dispatch(id string, expectedVersion int) (Request, error) {
	return s.move(id, Reserved, Dispatched, expectedVersion)
}
func (s *Scheduler) Release(id string, expectedVersion int) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return Request{}, errors.New("request missing")
	}
	if (r.State != Reserved && r.State != Dispatched) || r.Version != expectedVersion {
		return Request{}, errors.New("request conflict")
	}
	r.State = Released
	r.Version++
	r.UpdatedAt = s.clock().UTC()
	s.requests[id] = r
	return r, nil
}
func (s *Scheduler) move(id string, from, to State, expectedVersion int) (Request, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	if !ok {
		return Request{}, errors.New("request missing")
	}
	if r.State != from || r.Version != expectedVersion {
		return Request{}, errors.New("request conflict")
	}
	r.State = to
	r.Version++
	r.UpdatedAt = s.clock().UTC()
	s.requests[id] = r
	return r, nil
}
func (s *Scheduler) Get(id string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.requests[id]
	return r, ok
}
func (s *Scheduler) Queue(pool string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Request{}
	for _, r := range s.requests {
		if r.PoolID == pool && r.State == Waiting {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		if !out[i].StartsAt.Equal(out[j].StartsAt) {
			return out[i].StartsAt.Before(out[j].StartsAt)
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out
}
func (s *Scheduler) Expire(now time.Time) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Request{}
	for id, r := range s.requests {
		if r.State == Waiting && !now.Before(r.StartsAt) {
			r.State = Missed
			r.Version++
			r.UpdatedAt = now.UTC()
			s.requests[id] = r
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (s *Scheduler) coveredLocked(r Request) bool {
	return s.capacityLocked(r.PoolID, r.StartsAt, r.EndsAt) > 0
}
func (s *Scheduler) capacityLocked(pool string, start, end time.Time) int64 {
	var capacity int64
	for _, w := range s.windows[pool] {
		if !start.Before(w.StartsAt) && !end.After(w.EndsAt) {
			if capacity == 0 || w.Capacity < capacity {
				capacity = w.Capacity
			}
		}
	}
	return capacity
}
func overlaps(aStart, aEnd, bStart, bEnd time.Time) bool {
	return aStart.Before(bEnd) && bStart.Before(aEnd)
}

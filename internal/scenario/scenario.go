package scenario

import (
	"fmt"
	"sync"
	"time"
)

type Event struct {
	AssetID, VehicleID string
	Sequence           int
	ObservedAt         time.Time
	Payload            string
}
type Stream struct {
	mu   sync.Mutex
	last map[string]int
}

// Reservation defers publishing a sequence until the observation has been stored.
type Reservation struct {
	stream    *Stream
	key       string
	previous  int
	sequence  int
	committed bool
}

func New() *Stream { return &Stream{last: make(map[string]int)} }
func (s *Stream) Accept(e Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := e.AssetID + ":" + e.VehicleID
	if e.Sequence <= s.last[key] {
		return fmt.Errorf("sequence must advance")
	}
	if e.ObservedAt.IsZero() {
		return fmt.Errorf("observation time required")
	}
	s.last[key] = e.Sequence
	return nil
}

// Reserve validates a sequence without publishing its watermark.
func (s *Stream) Reserve(e Event) (*Reservation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := e.AssetID + ":" + e.VehicleID
	if e.Sequence <= s.last[key] {
		return nil, fmt.Errorf("sequence must advance")
	}
	if e.ObservedAt.IsZero() {
		return nil, fmt.Errorf("observation time required")
	}
	return &Reservation{stream: s, key: key, previous: s.last[key], sequence: e.Sequence}, nil
}

// Commit publishes a previously reserved sequence if no newer event won the watermark.
func (s *Stream) Commit(r *Reservation) error {
	if r == nil || r.stream != s {
		return fmt.Errorf("invalid sequence reservation")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.committed || s.last[r.key] != r.previous {
		return fmt.Errorf("sequence reservation is stale")
	}
	s.last[r.key] = r.sequence
	r.committed = true
	return nil
}

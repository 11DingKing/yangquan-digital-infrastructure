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

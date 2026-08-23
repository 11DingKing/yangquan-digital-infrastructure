package recovery

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type Checkpoint struct {
	JobID, State string
	SavedAt      time.Time
}
type Store struct {
	mu   sync.Mutex
	data map[string]Checkpoint
}

func New() *Store { return &Store{data: make(map[string]Checkpoint)} }
func (s *Store) Save(ctx context.Context, c Checkpoint) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if c.JobID == "" || c.State == "" {
		return fmt.Errorf("invalid checkpoint")
	}
	s.mu.Lock()
	s.data[c.JobID] = c
	s.mu.Unlock()
	return nil
}
func (s *Store) Load(id string) (Checkpoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.data[id]
	return c, ok
}
func (s *Store) Expired(id string, ttl time.Duration) bool {
	c, ok := s.Load(id)
	return !ok || time.Since(c.SavedAt) > ttl
}

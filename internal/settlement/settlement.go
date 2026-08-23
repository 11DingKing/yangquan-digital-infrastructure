package settlement

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrClosed = errors.New("settlement closed")

type Entry struct {
	ID, JobID      string
	Units, RateFen int64
	CreatedAt      time.Time
	Closed         bool
}
type Ledger struct {
	mu      sync.RWMutex
	entries map[string]Entry
}

func New() *Ledger { return &Ledger{entries: make(map[string]Entry)} }
func (l *Ledger) Open(e Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.ID == "" || e.JobID == "" || e.Units <= 0 || e.RateFen < 0 {
		return fmt.Errorf("invalid entry")
	}
	if _, ok := l.entries[e.ID]; ok {
		return errors.New("duplicate entry")
	}
	e.CreatedAt = time.Now().UTC()
	l.entries[e.ID] = e
	return nil
}
func (l *Ledger) Close(id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[id]
	if !ok {
		return errors.New("entry missing")
	}
	if e.Closed {
		return ErrClosed
	}
	e.Closed = true
	l.entries[id] = e
	return nil
}
func (l *Ledger) Amount(id string) (int64, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	e, ok := l.entries[id]
	if !ok {
		return 0, errors.New("entry missing")
	}
	return e.Units * e.RateFen, nil
}
func (l *Ledger) Outstanding() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	n := 0
	for _, e := range l.entries {
		if !e.Closed {
			n++
		}
	}
	return n
}

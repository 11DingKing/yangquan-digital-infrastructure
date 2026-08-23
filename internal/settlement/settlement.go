package settlement

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrClosed        = errors.New("settlement closed")
	ErrCloseConflict = errors.New("settlement close already in progress")
)

type Entry struct {
	ID, JobID      string
	Units, RateFen int64
	CreatedAt      time.Time
	Closed         bool
}
type Ledger struct {
	mu      sync.RWMutex
	entries map[string]Entry
	closing map[string]struct{}
}

type CloseReservation struct {
	ledger *Ledger
	id     string
	active bool
}

func New() *Ledger {
	return &Ledger{entries: make(map[string]Entry), closing: make(map[string]struct{})}
}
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
func (l *Ledger) PrepareClose(id string) (*CloseReservation, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[id]
	if !ok {
		return nil, errors.New("entry missing")
	}
	if e.Closed {
		return nil, ErrClosed
	}
	if _, ok := l.closing[id]; ok {
		return nil, ErrCloseConflict
	}
	l.closing[id] = struct{}{}
	return &CloseReservation{ledger: l, id: id, active: true}, nil
}
func (r *CloseReservation) Commit() {
	r.ledger.mu.Lock()
	defer r.ledger.mu.Unlock()
	if !r.active {
		return
	}
	e := r.ledger.entries[r.id]
	e.Closed = true
	r.ledger.entries[r.id] = e
	delete(r.ledger.closing, r.id)
	r.active = false
}
func (r *CloseReservation) Rollback() {
	r.ledger.mu.Lock()
	defer r.ledger.mu.Unlock()
	if !r.active {
		return
	}
	delete(r.ledger.closing, r.id)
	r.active = false
}
func (l *Ledger) Close(id string) error {
	reservation, err := l.PrepareClose(id)
	if err != nil {
		return err
	}
	reservation.Commit()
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

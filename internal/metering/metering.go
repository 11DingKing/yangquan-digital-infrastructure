package metering

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrDuplicate = errors.New("meter record already exists")
	ErrConflict  = errors.New("meter record is being finalized")
)

type Record struct {
	JobID            string
	Units, AmountFen int64
	At               time.Time
}
type Ledger struct {
	mu      sync.Mutex
	records map[string]Record
	pending map[string]struct{}
}

type Reservation struct {
	ledger *Ledger
	record Record
	active bool
}

func New() *Ledger {
	return &Ledger{records: make(map[string]Record), pending: make(map[string]struct{})}
}
func (l *Ledger) Prepare(r Record) (*Reservation, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.records[r.JobID]; ok {
		return nil, ErrDuplicate
	}
	if r.Units <= 0 || r.AmountFen < 0 {
		return nil, errors.New("invalid meter record")
	}
	if _, ok := l.pending[r.JobID]; ok {
		return nil, ErrConflict
	}
	l.pending[r.JobID] = struct{}{}
	return &Reservation{ledger: l, record: r, active: true}, nil
}
func (r *Reservation) Commit() {
	r.ledger.mu.Lock()
	defer r.ledger.mu.Unlock()
	if !r.active {
		return
	}
	r.ledger.records[r.record.JobID] = r.record
	delete(r.ledger.pending, r.record.JobID)
	r.active = false
}
func (r *Reservation) Rollback() {
	r.ledger.mu.Lock()
	defer r.ledger.mu.Unlock()
	if !r.active {
		return
	}
	delete(r.ledger.pending, r.record.JobID)
	r.active = false
}
func (l *Ledger) Record(r Record) error {
	reservation, err := l.Prepare(r)
	if err != nil {
		return err
	}
	reservation.Commit()
	return nil
}
func (l *Ledger) Get(id string) (Record, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r, ok := l.records[id]
	return r, ok
}
func (l *Ledger) Total() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	var n int64
	for _, r := range l.records {
		n += r.AmountFen
	}
	return n
}

package metering

import (
	"errors"
	"sync"
	"time"
)

var ErrDuplicate = errors.New("meter record already exists")

type Record struct {
	JobID            string
	Units, AmountFen int64
	At               time.Time
}
type Ledger struct {
	mu      sync.Mutex
	records map[string]Record
}

func New() *Ledger { return &Ledger{records: make(map[string]Record)} }
func (l *Ledger) Record(r Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.records[r.JobID]; ok {
		return ErrDuplicate
	}
	if r.Units <= 0 || r.AmountFen < 0 {
		return errors.New("invalid meter record")
	}
	l.records[r.JobID] = r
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

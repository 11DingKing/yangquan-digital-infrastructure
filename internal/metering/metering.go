package metering

import (
	"errors"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/pricing"
	"sync"
	"time"
)

var ErrDuplicate = errors.New("meter record already exists")

type Record struct {
	JobID            string
	Currency         string
	PlanVersion      int
	Units, AmountFen int64
	At               time.Time
}
type Ledger struct {
	mu      sync.Mutex
	records map[string]Record
	pending map[string]pricing.QuoteRef
}

func New() *Ledger {
	return &Ledger{records: make(map[string]Record), pending: make(map[string]pricing.QuoteRef)}
}

// Accept records the quote selected for a job before it starts running.
func (l *Ledger) Accept(jobID string, ref pricing.QuoteRef) error {
	if jobID == "" || ref.PlanID == "" {
		return errors.New("job and pricing reference required")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.records[jobID]; ok {
		return ErrDuplicate
	}
	if _, ok := l.pending[jobID]; ok {
		return errors.New("job already accepted")
	}
	l.pending[jobID] = ref
	return nil
}

// Complete calculates and stores the final meter record for an accepted job.
func (l *Ledger) Complete(jobID string, units int64, at time.Time, catalog *pricing.Catalog) (Record, error) {
	l.mu.Lock()
	ref, ok := l.pending[jobID]
	l.mu.Unlock()
	if !ok {
		return Record{}, errors.New("accepted job missing")
	}
	charge, err := catalog.Calculate(ref.PlanID, units, at)
	if err != nil {
		return Record{}, err
	}
	record := Record{JobID: jobID, Currency: charge.Currency, PlanVersion: charge.PlanVersion, Units: units, AmountFen: charge.TotalFen, At: at}
	if err := l.Record(record); err != nil {
		return Record{}, err
	}
	l.mu.Lock()
	delete(l.pending, jobID)
	l.mu.Unlock()
	return record, nil
}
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

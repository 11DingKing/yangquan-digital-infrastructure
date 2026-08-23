package metering

import (
	"errors"
	"sync"
	"testing"
)

func TestLedger(t *testing.T) {
	l := New()
	if e := l.Record(Record{JobID: "j1", Units: 2, AmountFen: 40}); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(l.Record(Record{JobID: "j1", Units: 2}), ErrDuplicate) {
		t.Fatal("duplicate accepted")
	}
	if l.Total() != 40 {
		t.Fatal(l.Total())
	}
	if _, ok := l.Get("j1"); !ok {
		t.Fatal("missing")
	}
}
func TestLedgerConcurrent(t *testing.T) {
	l := New()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = l.Record(Record{JobID: "same", Units: 1, AmountFen: 1}) }()
	}
	wg.Wait()
	if l.Total() != 1 {
		t.Fatal("duplicate write")
	}
}

package settlement

import (
	"testing"
	"time"
)

func TestSettlement(t *testing.T) {
	l := New()
	if e := l.Open(Entry{ID: "e", JobID: "j", Units: 10, RateFen: 3}); e != nil {
		t.Fatal(e)
	}
	amount, e := l.Amount("e")
	if e != nil || amount != 30 || l.Outstanding() != 1 {
		t.Fatal(amount, e)
	}
	if l.Close("e") != nil || l.Close("e") != ErrClosed {
		t.Fatal("close")
	}
}
func TestSettlementInput(t *testing.T) {
	l := New()
	_, err := l.Amount("missing")
	if l.Open(Entry{}) == nil || err == nil {
		t.Fatal("invalid")
	}
	_ = time.Now()
}

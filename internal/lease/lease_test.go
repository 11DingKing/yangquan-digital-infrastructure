package lease

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLeaseLifecycle(t *testing.T) {
	m := NewManager()
	l, e := m.Acquire(context.Background(), "pool", "job", time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = m.Acquire(context.Background(), "pool", "other", time.Minute); !errors.Is(e, ErrLeaseTaken) {
		t.Fatal(e)
	}
	renew, e := m.Renew(context.Background(), l, time.Minute)
	if e != nil || renew.Generation != 2 {
		t.Fatal(renew, e)
	}
	if e = m.Release(context.Background(), renew); e != nil {
		t.Fatal(e)
	}
	if _, ok := m.Active("pool"); ok {
		t.Fatal("still active")
	}
}
func TestLeaseExpiration(t *testing.T) {
	now := time.Now()
	m := NewManager()
	m.clock = func() time.Time { return now }
	l, e := m.Acquire(context.Background(), "p", "j", time.Second)
	if e != nil {
		t.Fatal(e)
	}
	now = now.Add(2 * time.Second)
	if _, e = m.Renew(context.Background(), l, time.Minute); !errors.Is(e, ErrLeaseExpired) {
		t.Fatal(e)
	}
	if n := m.Expire(now); n != 1 {
		t.Fatal(n)
	}
}
func TestLeaseCancellation(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	c()
	if _, e := NewManager().Acquire(ctx, "p", "j", time.Second); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

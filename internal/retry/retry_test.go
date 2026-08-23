package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryEventually(t *testing.T) {
	n := 0
	e := Policy{Attempts: 3, Base: time.Millisecond}.Do(context.Background(), func(context.Context) error {
		n++
		if n < 3 {
			return errors.New("try")
		}
		return nil
	})
	if e != nil || n != 3 {
		t.Fatal(e, n)
	}
}
func TestRetryExhausted(t *testing.T) {
	n := 0
	e := Policy{Attempts: 2, Base: time.Millisecond}.Do(context.Background(), func(context.Context) error { n++; return errors.New("no") })
	if e == nil || n != 2 {
		t.Fatal(e, n)
	}
}
func TestRetryCancelled(t *testing.T) {
	ctx, c := context.WithCancel(context.Background())
	c()
	if !errors.Is((Policy{}).Do(ctx, func(context.Context) error { return nil }), context.Canceled) {
		t.Fatal("not canceled")
	}
}

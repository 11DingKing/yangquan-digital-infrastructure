package retry

import (
	"context"
	"time"
)

type Policy struct {
	Attempts int
	Base     time.Duration
}

func (p Policy) Do(ctx context.Context, fn func(context.Context) error) error {
	if p.Attempts < 1 {
		p.Attempts = 1
	}
	if p.Base <= 0 {
		p.Base = time.Millisecond
	}
	var err error
	for i := 0; i < p.Attempts; i++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		if err = fn(ctx); err == nil {
			return nil
		}
		if i+1 < p.Attempts {
			t := time.NewTimer(p.Base * time.Duration(1<<i))
			select {
			case <-ctx.Done():
				t.Stop()
				return ctx.Err()
			case <-t.C:
			}
		}
	}
	return err
}

package telemetry

import (
	"context"
	"sync"
	"time"
)

type Span struct {
	Name              string
	Started, Finished time.Time
	Cancelled         bool
}
type Recorder struct {
	mu    sync.Mutex
	spans []Span
}

func (r *Recorder) Start(name string) func(error) {
	s := Span{Name: name, Started: time.Now().UTC()}
	return func(err error) {
		s.Finished = time.Now().UTC()
		s.Cancelled = err != nil
		r.mu.Lock()
		r.spans = append(r.spans, s)
		r.mu.Unlock()
	}
}
func (r *Recorder) Count() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.spans) }
func With(ctx context.Context, r *Recorder, name string) (context.Context, func(error)) {
	return ctx, r.Start(name)
}

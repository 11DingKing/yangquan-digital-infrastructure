package dispatch

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrStopped = errors.New("dispatcher stopped")

type Task struct {
	ID       string
	Run      func(context.Context) error
	Accepted func()
}
type Dispatcher struct {
	mu      sync.Mutex
	queue   []Task
	workers int
	stop    chan struct{}
	done    chan struct{}
}

func New(workers int) *Dispatcher {
	if workers < 1 {
		workers = 1
	}
	return &Dispatcher{workers: workers, stop: make(chan struct{}), done: make(chan struct{})}
}
func (d *Dispatcher) Submit(t Task) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	select {
	case <-d.stop:
		return ErrStopped
	default:
	}
	d.queue = append(d.queue, t)
	if t.Accepted != nil {
		t.Accepted()
	}
	return nil
}
func (d *Dispatcher) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < d.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				d.mu.Lock()
				if len(d.queue) == 0 {
					d.mu.Unlock()
					select {
					case <-ctx.Done():
						return
					case <-d.stop:
						return
					case <-time.After(time.Millisecond):
						continue
					}
				}
				t := d.queue[0]
				d.queue = d.queue[1:]
				d.mu.Unlock()
				_ = t.Run(ctx)
			}
		}()
	}
	wg.Wait()
	close(d.done)
}
func (d *Dispatcher) Stop() {
	select {
	case <-d.stop:
	default:
		close(d.stop)
	}
	select {
	case <-d.done:
	case <-time.After(time.Second):
	}
}

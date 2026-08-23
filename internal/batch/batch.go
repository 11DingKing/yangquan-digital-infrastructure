package batch

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type State string

const (
	Pending    State = "pending"
	Processing State = "processing"
	Completed  State = "completed"
	Partial    State = "partial"
	Rejected   State = "rejected"
)

type Item struct {
	ID                    string
	State                 State
	Message               string
	StartedAt, FinishedAt *time.Time
}
type Batch struct {
	ID                   string
	State                State
	Items                []Item
	CreatedAt, UpdatedAt time.Time
}
type Processor struct {
	mu      sync.Mutex
	batches map[string]Batch
}

func New() *Processor { return &Processor{batches: make(map[string]Batch)} }
func (p *Processor) Create(id string, ids []string) error {
	if id == "" || len(ids) == 0 {
		return errors.New("batch requires id and items")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.batches[id]; ok {
		return errors.New("batch exists")
	}
	items := make([]Item, len(ids))
	for i, item := range ids {
		if item == "" {
			return fmt.Errorf("empty item at %d", i)
		}
		items[i] = Item{ID: item, State: Pending}
	}
	now := time.Now().UTC()
	p.batches[id] = Batch{ID: id, State: Pending, Items: items, CreatedAt: now, UpdatedAt: now}
	return nil
}
func (p *Processor) Run(ctx context.Context, id string, fn func(context.Context, string) error) error {
	p.mu.Lock()
	b, ok := p.batches[id]
	if !ok {
		p.mu.Unlock()
		return errors.New("batch missing")
	}
	b.State = Processing
	p.batches[id] = b
	p.mu.Unlock()
	failed := 0
	for i := range b.Items {
		if e := ctx.Err(); e != nil {
			return e
		}
		started := time.Now().UTC()
		p.mu.Lock()
		b = p.batches[id]
		b.Items[i].State = Processing
		b.Items[i].StartedAt = &started
		p.batches[id] = b
		p.mu.Unlock()
		err := fn(ctx, b.Items[i].ID)
		finished := time.Now().UTC()
		p.mu.Lock()
		b = p.batches[id]
		b.Items[i].FinishedAt = &finished
		if err != nil {
			b.Items[i].State = Rejected
			b.Items[i].Message = err.Error()
			failed++
		} else {
			b.Items[i].State = Completed
		}
		b.UpdatedAt = finished
		p.batches[id] = b
		p.mu.Unlock()
	}
	p.mu.Lock()
	b = p.batches[id]
	if failed == 0 {
		b.State = Completed
	} else if failed == len(b.Items) {
		b.State = Rejected
	} else {
		b.State = Partial
	}
	p.batches[id] = b
	p.mu.Unlock()
	return nil
}

func (p *Processor) Process(ctx context.Context, id string, itemIDs []string, fn func(context.Context, string) error) (Batch, error) {
	if fn == nil {
		return Batch{}, errors.New("batch processor is required")
	}
	if err := p.Create(id, itemIDs); err != nil {
		return Batch{}, err
	}
	if err := p.Run(ctx, id, fn); err != nil {
		return Batch{}, err
	}
	result, ok := p.Get(id)
	if !ok {
		return Batch{}, errors.New("batch result missing")
	}
	return result, nil
}

func (p *Processor) Get(id string) (Batch, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.batches[id]
	b.Items = append([]Item(nil), b.Items...)
	return b, ok
}

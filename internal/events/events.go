package events

import (
	"sync"
	"time"
)

type Event struct {
	Topic, Aggregate string
	At               time.Time
}
type Bus struct {
	mu   sync.RWMutex
	subs map[string][]chan Event
}

func New() *Bus { return &Bus{subs: make(map[string][]chan Event)} }
func (b *Bus) Subscribe(topic string) <-chan Event {
	ch := make(chan Event, 8)
	b.mu.Lock()
	b.subs[topic] = append(b.subs[topic], ch)
	b.mu.Unlock()
	return ch
}
func (b *Bus) Publish(e Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs[e.Topic] {
		select {
		case ch <- e:
		default:
		}
	}
}

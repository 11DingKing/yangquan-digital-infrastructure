package auditlog

import (
	"fmt"
	"sync"
	"time"
)

type Event struct {
	Actor, Object, Action, Result, RequestID string
	At                                       time.Time
}
type Log struct {
	mu     sync.RWMutex
	events []Event
}

func (l *Log) Append(e Event) error {
	if e.Object == "" || e.Action == "" {
		return fmt.Errorf("audit object and action required")
	}
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	l.mu.Lock()
	l.events = append(l.events, e)
	l.mu.Unlock()
	return nil
}
func (l *Log) ForObject(obj string) []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Event, 0)
	for _, e := range l.events {
		if e.Object == obj {
			out = append(out, e)
		}
	}
	return out
}

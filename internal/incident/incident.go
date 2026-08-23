package incident

import (
	"fmt"
	"sync"
	"time"
)

type Status string

const (
	Open          Status = "open"
	Investigating Status = "investigating"
	Resolved      Status = "resolved"
	Closed        Status = "closed"
)

type Item struct {
	ID, Title       string
	EscalationOwner string
	Status          Status
	Opened, Changed time.Time
}
type Store struct {
	mu    sync.RWMutex
	items map[string]Item
}

func New() *Store { return &Store{items: make(map[string]Item)} }
func (s *Store) Open(id, title string) error {
	return s.OpenEscalation(id, title, "")
}

func (s *Store) OpenEscalation(id, title, owner string) error {
	if id == "" || title == "" {
		return fmt.Errorf("incident details required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[id]; ok {
		return fmt.Errorf("duplicate incident")
	}
	now := time.Now().UTC()
	s.items[id] = Item{ID: id, Title: title, EscalationOwner: owner, Status: Open, Opened: now, Changed: now}
	return nil
}
func (s *Store) Move(id string, to Status) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.items[id]
	if !ok {
		return fmt.Errorf("incident missing")
	}
	okMove := map[Status]map[Status]bool{Open: {Investigating: true}, Investigating: {Resolved: true, Open: true}, Resolved: {Closed: true}}
	if !okMove[i.Status][to] {
		return fmt.Errorf("invalid incident transition")
	}
	i.Status = to
	i.Changed = time.Now().UTC()
	s.items[id] = i
	return nil
}
func (s *Store) Get(id string) (Item, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	i, ok := s.items[id]
	return i, ok
}

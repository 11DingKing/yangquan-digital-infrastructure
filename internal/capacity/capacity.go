package capacity

import (
	"errors"
	"sync"
)

type Pool struct {
	ID             string
	Capacity, Used int64
	Version        int64
}
type Manager struct {
	mu    sync.Mutex
	pools map[string]Pool
}

func New() *Manager { return &Manager{pools: make(map[string]Pool)} }
func (m *Manager) Add(p Pool) error {
	if p.ID == "" || p.Capacity <= 0 {
		return errors.New("invalid pool")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.pools[p.ID]; ok {
		return errors.New("duplicate pool")
	}
	m.pools[p.ID] = p
	return nil
}
func (m *Manager) Reserve(id string, n int64) (Pool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pools[id]
	if !ok {
		return p, errors.New("pool missing")
	}
	if n <= 0 || p.Used+n > p.Capacity {
		return p, errors.New("capacity unavailable")
	}
	p.Used += n
	p.Version++
	m.pools[id] = p
	return p, nil
}
func (m *Manager) Release(id string, n int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pools[id]
	if !ok {
		return errors.New("pool missing")
	}
	if n < 0 || n > p.Used {
		return errors.New("invalid release")
	}
	p.Used -= n
	p.Version++
	m.pools[id] = p
	return nil
}

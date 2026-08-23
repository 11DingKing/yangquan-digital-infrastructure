package lease

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrLeaseTaken = errors.New("lease already held")
var ErrLeaseExpired = errors.New("lease expired")
var ErrLeaseChanged = errors.New("lease changed")

type Lease struct {
	ID, Resource, Holder string
	ExpiresAt            time.Time
	Generation           int64
}

type Manager struct {
	mu     sync.Mutex
	leases map[string]Lease
	clock  func() time.Time
}

func NewManager() *Manager { return &Manager{leases: make(map[string]Lease), clock: time.Now} }

func NewManagerWithClock(clock func() time.Time) *Manager {
	if clock == nil {
		clock = time.Now
	}
	return &Manager{leases: make(map[string]Lease), clock: clock}
}

type Authorizer interface {
	Authorize(context.Context, Lease) error
}

func (m *Manager) Authorize(ctx context.Context, lease Lease) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[lease.Resource]
	if !ok || current.ID != lease.ID || current.Generation != lease.Generation {
		return ErrLeaseChanged
	}
	if !current.ExpiresAt.After(m.clock()) {
		return ErrLeaseExpired
	}
	return nil
}

func (m *Manager) Acquire(ctx context.Context, resource, holder string, ttl time.Duration) (Lease, error) {
	if err := ctx.Err(); err != nil {
		return Lease{}, err
	}
	if resource == "" || holder == "" || ttl <= 0 {
		return Lease{}, fmt.Errorf("resource, holder and ttl are required")
	}
	now := m.clock().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	if current, ok := m.leases[resource]; ok && current.ExpiresAt.After(now) {
		return Lease{}, ErrLeaseTaken
	}
	lease := Lease{ID: fmt.Sprintf("%s-%d", resource, now.UnixNano()), Resource: resource, Holder: holder, ExpiresAt: now.Add(ttl), Generation: 1}
	if previous, ok := m.leases[resource]; ok {
		lease.Generation = previous.Generation + 1
	}
	m.leases[resource] = lease
	return lease, nil
}

func (m *Manager) Renew(ctx context.Context, lease Lease, ttl time.Duration) (Lease, error) {
	if err := ctx.Err(); err != nil {
		return Lease{}, err
	}
	if ttl <= 0 {
		return Lease{}, errors.New("ttl must be positive")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[lease.Resource]
	if !ok || current.ID != lease.ID || current.Generation != lease.Generation {
		return Lease{}, ErrLeaseChanged
	}
	if !current.ExpiresAt.After(m.clock()) {
		return Lease{}, ErrLeaseExpired
	}
	current.ExpiresAt = m.clock().UTC().Add(ttl)
	current.Generation++
	m.leases[lease.Resource] = current
	return current, nil
}

func (m *Manager) Release(ctx context.Context, lease Lease) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.leases[lease.Resource]
	if !ok || current.ID != lease.ID || current.Generation != lease.Generation {
		return ErrLeaseChanged
	}
	delete(m.leases, lease.Resource)
	return nil
}

func (m *Manager) Active(resource string) (Lease, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	lease, ok := m.leases[resource]
	if !ok || !lease.ExpiresAt.After(m.clock()) {
		return Lease{}, false
	}
	return lease, true
}

func (m *Manager) Expire(now time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for resource, lease := range m.leases {
		if !lease.ExpiresAt.After(now) {
			delete(m.leases, resource)
			n++
		}
	}
	return n
}

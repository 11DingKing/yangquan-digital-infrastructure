package grants

import (
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"sync"
)

type Registry struct {
	mu    sync.RWMutex
	state map[string]string
}

func New() *Registry { return &Registry{state: make(map[string]string)} }
func (r *Registry) Request(id string) error {
	if id == "" {
		return fmt.Errorf("asset required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.state[id]; ok {
		return domain.ErrConflict
	}
	r.state[id] = "requested"
	return nil
}
func (r *Registry) Approve(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state[id] != "requested" {
		return domain.ErrConflict
	}
	r.state[id] = "approved"
	return nil
}
func (r *Registry) Active(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.state[id] == "approved" || r.state[id] == "active"
}

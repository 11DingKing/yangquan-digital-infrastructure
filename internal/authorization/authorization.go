package authorization

import (
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"sync"
)

type Grant struct {
	UserID, AssetID string
	Expires         int64
}
type Table struct {
	mu     sync.RWMutex
	grants map[string]Grant
}

func New() *Table { return &Table{grants: make(map[string]Grant)} }
func (t *Table) Put(g Grant) error {
	if g.UserID == "" || g.AssetID == "" {
		return fmt.Errorf("grant identities required")
	}
	t.mu.Lock()
	t.grants[g.UserID+":"+g.AssetID] = g
	t.mu.Unlock()
	return nil
}
func (t *Table) Can(user, asset string, now int64) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	g, ok := t.grants[user+":"+asset]
	return ok && (g.Expires == 0 || g.Expires > now)
}
func Require(role domain.Role, need domain.Role) error {
	if role == need || role == domain.RoleOperator {
		return nil
	}
	return domain.ErrForbidden
}

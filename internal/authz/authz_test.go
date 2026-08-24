package authz

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
)

func TestRoles(t *testing.T) {
	if Can(domain.RoleOperator, "write") != nil || Can(domain.RoleAnalyst, "read") != nil || Can(domain.RoleAnalyst, "write") == nil {
		t.Fatal("roles")
	}
}
func TestUnknown(t *testing.T) {
	if Can("unknown", "read") == nil {
		t.Fatal("unknown")
	}
}

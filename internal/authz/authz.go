package authz

import (
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
)

func Can(role domain.Role, action string) error {
	switch role {
	case domain.RoleOperator:
		return nil
	case domain.RoleAnalyst:
		if action == "read" || action == "quality" {
			return nil
		}
	default:
		return fmt.Errorf("unknown role")
	}
	return fmt.Errorf("%s cannot %s", role, action)
}

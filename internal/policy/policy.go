package policy

import (
	"fmt"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type Decision struct {
	Allowed   bool
	Reason    string
	CheckedAt time.Time
}
type Engine struct {
	MaxRows  int64
	MinScore int
}

func (e Engine) AuthorizeAsset(a domain.Asset, role domain.Role) Decision {
	now := time.Now().UTC()
	if role != domain.RoleOperator {
		return Decision{Reason: "operator role required", CheckedAt: now}
	}
	if a.State != domain.AssetPublished {
		return Decision{Reason: "asset is not published", CheckedAt: now}
	}
	if a.RowCount > e.MaxRows {
		return Decision{Reason: "asset exceeds policy capacity", CheckedAt: now}
	}
	return Decision{Allowed: true, CheckedAt: now}
}
func (e Engine) AcceptQuality(score int) error {
	if score < e.MinScore || score > 100 {
		return fmt.Errorf("quality score outside policy")
	}
	return nil
}

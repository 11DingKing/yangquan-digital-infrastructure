package retention

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

func Keep(a domain.Asset, now time.Time) bool {
	return a.CreatedAt.Add(365 * 24 * time.Hour).After(now)
}

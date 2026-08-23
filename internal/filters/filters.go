package filters

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"strings"
)

func MatchAsset(a domain.Asset, q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q == "" || strings.Contains(strings.ToLower(a.Name), q) || strings.Contains(strings.ToLower(a.Classification), q)
}

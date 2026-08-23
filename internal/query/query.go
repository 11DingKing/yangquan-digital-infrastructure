package query

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"sort"
	"strings"
)

type Filter struct {
	State  domain.AssetState
	Search string
	Limit  int
}

func Assets(in []domain.Asset, f Filter) []domain.Asset {
	out := make([]domain.Asset, 0, len(in))
	for _, a := range in {
		if f.State != "" && a.State != f.State {
			continue
		}
		if f.Search != "" && !strings.Contains(strings.ToLower(a.Name), strings.ToLower(f.Search)) {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out
}

package policy

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
	"time"
)

func asset(state domain.AssetState, rows int64) domain.Asset {
	return domain.Asset{ID: "a", State: state, RowCount: rows, CreatedAt: time.Now()}
}
func TestAuthorize(t *testing.T) {
	e := Engine{MaxRows: 100}
	if !e.AuthorizeAsset(asset(domain.AssetPublished, 10), domain.RoleOperator).Allowed {
		t.Fatal("operator denied")
	}
	for _, x := range []Decision{e.AuthorizeAsset(asset(domain.AssetDraft, 10), domain.RoleOperator), e.AuthorizeAsset(asset(domain.AssetPublished, 10), domain.RoleAnalyst), e.AuthorizeAsset(asset(domain.AssetPublished, 101), domain.RoleOperator)} {
		if x.Allowed {
			t.Fatal("invalid authorization")
		}
	}
}
func TestQualityPolicy(t *testing.T) {
	e := Engine{MinScore: 70}
	if e.AcceptQuality(80) != nil || e.AcceptQuality(40) == nil || e.AcceptQuality(101) == nil {
		t.Fatal("quality policy")
	}
}
func TestDecisionTimestamp(t *testing.T) {
	d := Engine{MaxRows: 1}.AuthorizeAsset(asset(domain.AssetPublished, 1), domain.RoleOperator)
	if d.CheckedAt.IsZero() {
		t.Fatal("timestamp missing")
	}
}

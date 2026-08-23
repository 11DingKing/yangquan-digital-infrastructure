package query

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
	"time"
)

func TestFilterAndSort(t *testing.T) {
	now := time.Now()
	in := []domain.Asset{{ID: "old", Name: "Traffic", State: domain.AssetPublished, CreatedAt: now.Add(-time.Hour)}, {ID: "new", Name: "AI Road", State: domain.AssetDraft, CreatedAt: now}}
	out := Assets(in, Filter{Search: "ai", Limit: 2})
	if len(out) != 1 || out[0].ID != "new" {
		t.Fatal(out)
	}
}
func TestStateFilter(t *testing.T) {
	in := []domain.Asset{{ID: "a", State: domain.AssetPublished}, {ID: "b", State: domain.AssetDraft}}
	if got := Assets(in, Filter{State: domain.AssetPublished}); len(got) != 1 || got[0].ID != "a" {
		t.Fatal(got)
	}
}
func TestLimit(t *testing.T) {
	in := []domain.Asset{{ID: "a"}, {ID: "b"}}
	if len(Assets(in, Filter{Limit: 1})) != 1 {
		t.Fatal("limit")
	}
}

package filters

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
)

func TestMatch(t *testing.T) {
	a := domain.Asset{Name: "Road Telemetry", Classification: "public"}
	if !MatchAsset(a, "road") || !MatchAsset(a, "PUBLIC") || MatchAsset(a, "missing") {
		t.Fatal("filter")
	}
}

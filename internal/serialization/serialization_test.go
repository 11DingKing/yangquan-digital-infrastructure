package serialization

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
	"time"
)

func TestAssetView(t *testing.T) {
	a := domain.Asset{ID: "a", Name: "road", State: domain.AssetPublished, RowCount: 2, UpdatedAt: time.Unix(1, 0)}
	v := Asset(a)
	if v.ID != "a" || v.State != "published" || v.RowCount != 2 {
		t.Fatal(v)
	}
	if _, e := Encode(v); e != nil {
		t.Fatal(e)
	}
}

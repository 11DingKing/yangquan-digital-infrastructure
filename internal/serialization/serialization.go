package serialization

import (
	"encoding/json"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"time"
)

type AssetView struct {
	ID, Name, State string
	RowCount        int64
	UpdatedAt       string
}

func Asset(a domain.Asset) AssetView {
	return AssetView{ID: a.ID, Name: a.Name, State: string(a.State), RowCount: a.RowCount, UpdatedAt: a.UpdatedAt.UTC().Format(time.RFC3339)}
}
func Encode(v any) ([]byte, error) { return json.Marshal(v) }

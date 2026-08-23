package grants

import (
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/domain"
	"testing"
)

func TestGrantFlow(t *testing.T) {
	r := New()
	if r.Request("a") != nil || r.Approve("a") != nil || !r.Active("a") {
		t.Fatal("flow")
	}
	if r.Request("a") != domain.ErrConflict || r.Approve("missing") != domain.ErrConflict {
		t.Fatal("conflict")
	}
}
func TestGrantInput(t *testing.T) {
	if New().Request("") == nil {
		t.Fatal("empty")
	}
}

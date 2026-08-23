package operations

import (
	"testing"
	"time"
)

func TestTaskFlow(t *testing.T) {
	b := New()
	if b.Create(Task{ID: "t", AssetID: "a", DueAt: time.Now().Add(time.Hour)}) != nil {
		t.Fatal("create")
	}
	if b.Assign("t", "worker", 1) != nil || b.Start("t", 2) != nil || b.Complete("t", 3) != nil {
		t.Fatal("flow")
	}
	got, _ := b.Get("t")
	if got.State != Done || got.Version != 4 {
		t.Fatal(got)
	}
}
func TestTaskConflict(t *testing.T) {
	b := New()
	_ = b.Create(Task{ID: "t", AssetID: "a", DueAt: time.Now()})
	if b.Start("t", 1) == nil || b.Assign("t", "", 1) == nil || b.Assign("missing", "x", 1) == nil {
		t.Fatal("invalid")
	}
}

package lifecycle

import "testing"

func TestLifecycle(t *testing.T) {
	i, e := Move(Item{State: "queued"}, "running")
	if e != nil || i.State != "running" {
		t.Fatal(i, e)
	}
	if _, e = Move(i, "queued"); e == nil {
		t.Fatal("backward")
	}
}

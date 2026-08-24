package limits

import "testing"

func TestQuota(t *testing.T) {
	q := Quota{Capacity: 10, Used: 4}
	if q.Available() != 6 || q.Reserve(6) != nil || q.Reserve(7) == nil {
		t.Fatal("quota")
	}
	if (Quota{Capacity: 1}).Reserve(0) == nil {
		t.Fatal("zero")
	}
}

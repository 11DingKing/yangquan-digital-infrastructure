package pagination

import "testing"

func TestPagination(t *testing.T) {
	if Normalize(0, -1).Limit != 20 || Normalize(1000, 0).Limit != 100 {
		t.Fatal("normalize")
	}
	if got := Slice([]int{1, 2, 3}, Page{Limit: 2, Offset: 1}); len(got) != 2 || got[0] != 2 {
		t.Fatal(got)
	}
	if len(Slice([]int{1}, Page{Limit: 2, Offset: 5})) != 0 {
		t.Fatal("empty")
	}
}

package lineage

import "testing"

func TestLineageGraph(t *testing.T) {
	g := New()
	if g.Link(Edge{From: "raw", To: "clean", Relation: "derived", Version: 1}) != nil || g.Link(Edge{From: "clean", To: "feature", Relation: "derived", Version: 1}) != nil {
		t.Fatal("link")
	}
	if len(g.Downstream("raw")) != 2 {
		t.Fatal("downstream")
	}
	if g.Link(Edge{From: "feature", To: "raw", Relation: "derived", Version: 1}) == nil {
		t.Fatal("cycle")
	}
	if g.Unlink("raw", "clean", 2) == nil || g.Unlink("raw", "clean", 1) != nil {
		t.Fatal("unlink")
	}
}
func TestLineageInput(t *testing.T) {
	g := New()
	if g.Link(Edge{From: "x", To: "x"}) == nil {
		t.Fatal("self")
	}
	if g.Unlink("x", "y", 1) == nil {
		t.Fatal("missing")
	}
}

package lineage

import "testing"

func TestRejectedLineageLinkDoesNotPolluteGraph(t *testing.T) {
	cycle := New()
	for _, edge := range []Edge{
		{From: "raw", To: "clean", Relation: "derived", Version: 1},
		{From: "clean", To: "feature", Relation: "derived", Version: 1},
	} {
		if err := cycle.Link(edge); err != nil {
			t.Fatalf("seed lineage: %v", err)
		}
	}
	if err := cycle.Link(Edge{From: "feature", To: "raw", Relation: "derived", Version: 1}); err == nil {
		t.Fatal("cycle link unexpectedly succeeded")
	}
	if got := cycle.Downstream("feature"); len(got) != 0 {
		t.Fatalf("rejected cycle remained visible: %#v", got)
	}
	if err := cycle.Link(Edge{From: "raw", To: "clean", Relation: "derived", Version: 2}); err != nil {
		t.Fatalf("new lineage version blocked after rejection: %v", err)
	}
	if got := cycle.Downstream("raw"); len(got) != 2 || got[0].Version != 2 {
		t.Fatalf("valid version not published: %#v", got)
	}
	if err := cycle.Unlink("raw", "clean", 2); err != nil {
		t.Fatalf("unlink valid version: %v", err)
	}
	if got := cycle.Downstream("raw"); len(got) != 0 {
		t.Fatalf("removed lineage still visible: %#v", got)
	}

	stale := New()
	if err := stale.Link(Edge{From: "raw", To: "clean", Relation: "derived", Version: 3}); err != nil {
		t.Fatalf("seed versioned lineage: %v", err)
	}
	if err := stale.Link(Edge{From: "raw", To: "clean", Relation: "derived", Version: 2}); err == nil {
		t.Fatal("stale lineage unexpectedly succeeded")
	}
	if got := stale.Downstream("raw"); len(got) != 1 || got[0].Version != 3 {
		t.Fatalf("stale link replaced existing edge: %#v", got)
	}
}

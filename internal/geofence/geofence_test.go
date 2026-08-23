package geofence

import "testing"

func TestGeofence(t *testing.T) {
	f := New()
	p := Polygon{ID: "g", Version: 1, Vertices: []Point{{0, 0}, {0, 10}, {10, 10}, {10, 0}}}
	if f.Put(p) != nil {
		t.Fatal("put")
	}
	if !f.Contains("g", Point{5, 5}) || f.Contains("g", Point{20, 5}) {
		t.Fatal("contains")
	}
	if f.Put(Polygon{ID: "g", Version: 1, Vertices: p.Vertices}) == nil {
		t.Fatal("stale")
	}
}
func TestGeofenceInput(t *testing.T) {
	f := New()
	if f.Put(Polygon{ID: "x"}) == nil || f.Put(Polygon{ID: "x", Vertices: []Point{{0, 0}, {100, 0}, {0, 1}}}) == nil {
		t.Fatal("invalid")
	}
}

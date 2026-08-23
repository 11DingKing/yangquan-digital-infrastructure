package catalog

import (
	"testing"
	"time"
)

func TestCatalogVersioning(t *testing.T) {
	c := New()
	now := time.Now()
	if c.Put(Item{ID: "a", Name: "Road", Updated: now}) != nil {
		t.Fatal("put")
	}
	if c.Put(Item{ID: "a", Name: "Old", Updated: now.Add(-time.Minute)}) == nil {
		t.Fatal("stale")
	}
	i, ok := c.Get("a")
	if !ok || i.Name != "Road" {
		t.Fatal(i, ok)
	}
}
func TestCatalogSearch(t *testing.T) {
	c := New()
	now := time.Now()
	_ = c.Put(Item{ID: "a", Name: "Road Sensors", Updated: now})
	_ = c.Put(Item{ID: "b", Name: "Compute", Updated: now.Add(time.Minute)})
	out := c.Search("road")
	if len(out) != 1 || out[0].ID != "a" {
		t.Fatal(out)
	}
}
func TestCatalogInput(t *testing.T) {
	if New().Put(Item{ID: "a"}) == nil {
		t.Fatal("invalid")
	}
}

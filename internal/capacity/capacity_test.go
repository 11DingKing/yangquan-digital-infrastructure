package capacity

import (
	"sync"
	"testing"
)

func TestPoolLifecycle(t *testing.T) {
	m := New()
	if m.Add(Pool{ID: "p", Capacity: 10}) != nil {
		t.Fatal("add")
	}
	if _, e := m.Reserve("p", 4); e != nil {
		t.Fatal(e)
	}
	if _, e := m.Reserve("p", 7); e == nil {
		t.Fatal("overbook")
	}
	if e := m.Release("p", 2); e != nil {
		t.Fatal(e)
	}
	if e := m.Release("p", 9); e == nil {
		t.Fatal("overrelease")
	}
}
func TestPoolConcurrency(t *testing.T) {
	m := New()
	_ = m.Add(Pool{ID: "p", Capacity: 10})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = m.Reserve("p", 1) }()
	}
	wg.Wait()
	p, e := m.Reserve("p", 1)
	if e == nil || p.Used > 10 {
		t.Fatal(p, e)
	}
}
func TestPoolInput(t *testing.T) {
	m := New()
	if m.Add(Pool{Capacity: 1}) == nil || m.Add(Pool{ID: "p", Capacity: 0}) == nil {
		t.Fatal("invalid")
	}
	if _, e := m.Reserve("missing", 1); e == nil {
		t.Fatal("missing")
	}
}

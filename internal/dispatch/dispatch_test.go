package dispatch

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestDispatch(t *testing.T) {
	d := New(2)
	ctx, c := context.WithCancel(context.Background())
	defer c()
	var n atomic.Int32
	go d.Run(ctx)
	for i := 0; i < 10; i++ {
		if e := d.Submit(Task{ID: "t", Run: func(context.Context) error { n.Add(1); return nil }}); e != nil {
			t.Fatal(e)
		}
	}
	time.Sleep(20 * time.Millisecond)
	c()
	d.Stop()
	if n.Load() == 0 {
		t.Fatal("no tasks")
	}
}
func TestStopped(t *testing.T) {
	d := New(1)
	d.Stop()
	if d.Submit(Task{}) != ErrStopped {
		t.Fatal("accepted")
	}
}

package events

import (
	"testing"
	"time"
)

func TestBus(t *testing.T) {
	b := New()
	ch := b.Subscribe("job")
	b.Publish(Event{Topic: "job", Aggregate: "j", At: time.Now()})
	select {
	case e := <-ch:
		if e.Aggregate != "j" {
			t.Fatal(e)
		}
	default:
		t.Fatal("event missing")
	}
}

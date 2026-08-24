package auditlog

import (
	"testing"
	"time"
)

func TestAppendAndFilter(t *testing.T) {
	l := new(Log)
	if e := l.Append(Event{Object: "job-1", Action: "plan"}); e != nil {
		t.Fatal(e)
	}
	if e := l.Append(Event{Object: "job-2", Action: "run", At: time.Now()}); e != nil {
		t.Fatal(e)
	}
	if len(l.ForObject("job-1")) != 1 {
		t.Fatal("filter")
	}
}
func TestRejectInvalid(t *testing.T) {
	l := new(Log)
	if l.Append(Event{Action: "x"}) == nil || l.Append(Event{Object: "x"}) == nil {
		t.Fatal("invalid accepted")
	}
}

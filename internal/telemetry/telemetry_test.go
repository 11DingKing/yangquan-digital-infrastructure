package telemetry

import (
	"context"
	"errors"
	"testing"
)

func TestRecorder(t *testing.T) {
	r := new(Recorder)
	ctx, done := With(context.Background(), r, "plan")
	if ctx == nil {
		t.Fatal("ctx")
	}
	done(nil)
	if r.Count() != 1 {
		t.Fatal("count")
	}
	_, done = With(ctx, r, "cancel")
	done(errors.New("timeout"))
	if r.Count() != 2 {
		t.Fatal("cancel")
	}
}

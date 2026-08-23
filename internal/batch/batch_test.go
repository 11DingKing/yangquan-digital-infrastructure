package batch

import (
	"context"
	"errors"
	"testing"
)

func TestBatchPartial(t *testing.T) {
	p := New()
	if p.Create("b", []string{"a", "b", "c"}) != nil {
		t.Fatal("create")
	}
	err := p.Run(context.Background(), "b", func(_ context.Context, id string) error {
		if id == "b" {
			return errors.New("bad event")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := p.Get("b")
	if b.State != Partial || b.Items[1].State != Rejected || b.Items[0].State != Completed {
		t.Fatal(b)
	}
}
func TestBatchInput(t *testing.T) {
	p := New()
	if p.Create("", []string{"a"}) == nil || p.Create("b", nil) == nil || p.Create("b", []string{""}) == nil {
		t.Fatal("invalid")
	}
}

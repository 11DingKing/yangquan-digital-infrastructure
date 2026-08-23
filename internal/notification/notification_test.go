package notification

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNotification(t *testing.T) {
	q := New()
	m, e := q.Enqueue(Message{ID: "m", Recipient: "ops", Template: "job", DedupKey: "d", Channel: Webhook})
	if e != nil {
		t.Fatal(e)
	}
	same, e := q.Enqueue(Message{ID: "other", Recipient: "ops", Template: "job", DedupKey: "d", Channel: Webhook})
	if e != nil || same.ID != m.ID {
		t.Fatal(same, e)
	}
	claimed := q.Claim(1, time.Now().Add(time.Second))
	if len(claimed) != 1 {
		t.Fatal(claimed)
	}
	if e = q.Complete(claimed[0].ID, claimed[0].Version); e != nil {
		t.Fatal(e)
	}
	got, _ := q.Get("m")
	if got.State != Sent {
		t.Fatal(got)
	}
}
func TestNotificationRetry(t *testing.T) {
	q := New()
	q.clock = time.Now
	_, _ = q.Enqueue(Message{ID: "m", Recipient: "ops", Template: "job", DedupKey: "d", Channel: Webhook, MaxAttempts: 2})
	claimed := q.Claim(1, time.Now().Add(time.Second))
	if q.Fail("m", claimed[0].Version, errors.New("down"), time.Second) != nil {
		t.Fatal("fail")
	}
	got, _ := q.Get("m")
	if got.State != Retry {
		t.Fatal(got)
	}
}
func TestNotificationValidation(t *testing.T) {
	if _, e := New().Enqueue(Message{}); e == nil {
		t.Fatal("empty")
	}
	q := New()
	_, _ = q.Enqueue(Message{ID: "m", Recipient: "r", Template: "t", DedupKey: "d", Channel: Email})
	if q.Suppress("m", "", 1) == nil {
		t.Fatal("reason")
	}
	if q.Run(context.Background(), func(context.Context, Message) error { return nil }) != nil {
		t.Fatal("run")
	}
}

package ingestion

import (
	"context"
	"testing"
	"time"
)

func TestIngestion(t *testing.T) {
	s := New()
	now := time.Now()
	o := Observation{ID: "o1", AssetID: "a", SourceID: "v", Sequence: 1, ObservedAt: now, Payload: []byte("event")}
	r, e := s.Accept(context.Background(), o)
	if e != nil || r.State != Stored {
		t.Fatal(r, e)
	}
	r, e = s.Accept(context.Background(), o)
	if e != nil || r.State != Duplicate {
		t.Fatal(r, e)
	}
	got, ok := s.Get("o1")
	if !ok || string(got.Payload) != "event" {
		t.Fatal(got, ok)
	}
}
func TestIngestionSequence(t *testing.T) {
	s := New()
	now := time.Now()
	_, _ = s.Accept(context.Background(), Observation{ID: "a", AssetID: "asset", SourceID: "source", Sequence: 2, ObservedAt: now, Payload: []byte("a")})
	r, e := s.Accept(context.Background(), Observation{ID: "b", AssetID: "asset", SourceID: "source", Sequence: 1, ObservedAt: now, Payload: []byte("b")})
	if e != nil || r.State != Quarantined {
		t.Fatal(r, e)
	}
}
func TestIngestionBatchAndQuery(t *testing.T) {
	s := New()
	now := time.Now()
	result := s.AcceptBatch(context.Background(), []Observation{{ID: "a", AssetID: "x", SourceID: "s", Sequence: 1, ObservedAt: now, Payload: []byte("1")}, {ID: "b", AssetID: "x", SourceID: "s", Sequence: 2, ObservedAt: now.Add(time.Second), Payload: []byte("2")}, {ID: "bad"}})
	if result.Accepted != 2 || result.Rejected != 1 {
		t.Fatal(result)
	}
	if got := s.ByAsset("x", now.Add(-time.Second), now.Add(time.Minute)); len(got) != 2 || got[0].ID != "a" {
		t.Fatal(got)
	}
	if s.DeleteBefore(now.Add(time.Millisecond)) != 1 {
		t.Fatal("delete")
	}
}
func TestIngestionValidation(t *testing.T) {
	s := New()
	if _, e := s.Accept(context.Background(), Observation{}); e == nil {
		t.Fatal("invalid")
	}
	o := Observation{ID: "x", AssetID: "a", SourceID: "s", Sequence: 1, ObservedAt: time.Now(), Payload: []byte("x"), Checksum: "wrong"}
	r, e := s.Accept(context.Background(), o)
	if e != nil || r.State != Quarantined {
		t.Fatal(r, e)
	}
}

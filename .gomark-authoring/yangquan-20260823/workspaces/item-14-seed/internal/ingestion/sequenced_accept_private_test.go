package ingestion_test

import (
	"context"
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/ingestion"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/scenario"
)

func TestRejectedObservationDoesNotAdvanceVehicleSequence(t *testing.T) {
	ctx := context.Background()
	stream := scenario.New()
	store := ingestion.New()
	baseTime := time.Date(2026, 8, 24, 6, 0, 0, 0, time.UTC)

	if err := stream.Accept(scenario.Event{AssetID: "asset-1", VehicleID: "vehicle-1", Sequence: 10, ObservedAt: baseTime}); err != nil {
		t.Fatalf("seed stream: %v", err)
	}
	seed := ingestion.Observation{ID: "obs-10", AssetID: "asset-1", SourceID: "vehicle-1", Sequence: 10, ObservedAt: baseTime, Payload: []byte("ten")}
	if receipt, err := store.Accept(ctx, seed); err != nil || receipt.State != ingestion.Stored {
		t.Fatalf("seed observation: receipt=%+v err=%v", receipt, err)
	}

	duplicate := ingestion.Observation{ID: "obs-10", AssetID: "asset-1", SourceID: "vehicle-1", Sequence: 11, ObservedAt: baseTime.Add(time.Minute), Payload: []byte("eleven")}
	receipt, err := store.AcceptSequenced(ctx, stream, scenario.Event{AssetID: "asset-1", VehicleID: "vehicle-1", Sequence: 11, ObservedAt: baseTime.Add(time.Minute)}, duplicate)
	if err == nil || receipt.State == ingestion.Stored {
		t.Fatalf("duplicate observation was accepted: receipt=%+v err=%v", receipt, err)
	}

	corrected := duplicate
	corrected.ID = "obs-11"
	receipt, err = store.AcceptSequenced(ctx, stream, scenario.Event{AssetID: "asset-1", VehicleID: "vehicle-1", Sequence: 11, ObservedAt: baseTime.Add(time.Minute)}, corrected)
	if err != nil || receipt.State != ingestion.Stored {
		t.Fatalf("sequence 11 could not be retried: receipt=%+v err=%v", receipt, err)
	}
	next := corrected
	next.ID = "obs-12"
	next.Sequence = 12
	next.ObservedAt = baseTime.Add(2 * time.Minute)
	receipt, err = store.AcceptSequenced(ctx, stream, scenario.Event{AssetID: "asset-1", VehicleID: "vehicle-1", Sequence: 12, ObservedAt: next.ObservedAt}, next)
	if err != nil || receipt.State != ingestion.Stored {
		t.Fatalf("sequence 12 did not continue: receipt=%+v err=%v", receipt, err)
	}

	if _, ok := store.Get("obs-10"); !ok {
		t.Fatal("seed observation disappeared")
	}
	if _, ok := store.Get("obs-11"); !ok {
		t.Fatal("corrected sequence 11 was not persisted")
	}
	if _, ok := store.Get("obs-12"); !ok {
		t.Fatal("sequence 12 was not persisted")
	}
}

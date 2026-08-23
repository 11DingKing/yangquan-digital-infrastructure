package delivery_test

import (
	"errors"
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/delivery"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/metering"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/settlement"
)

func TestDeliveryBillingFailureLeavesCompletionRetryable(t *testing.T) {
	deliveries := delivery.New()
	meters := metering.New()
	settlements := settlement.New()
	coordinator := delivery.NewBillingCoordinator(deliveries, meters, settlements)

	sending := prepareSendingDelivery(t, deliveries, "delivery-conflict", "job-conflict")
	if err := settlements.Open(settlement.Entry{ID: "settlement-conflict", JobID: sending.JobID, Units: 4, RateFen: 25}); err != nil {
		t.Fatalf("open settlement: %v", err)
	}
	record := metering.Record{JobID: sending.JobID, Units: 4, AmountFen: 100}
	blocker, err := meters.Prepare(record)
	if err != nil {
		t.Fatalf("reserve conflicting meter write: %v", err)
	}

	_, err = coordinator.Complete(sending.ID, sending.Version, "settlement-conflict", record)
	if !errors.Is(err, metering.ErrConflict) {
		t.Errorf("complete error = %v, want meter conflict", err)
	}
	stored, ok := deliveries.Get(sending.ID)
	if !ok {
		t.Fatalf("delivery disappeared after billing conflict")
	}
	if stored.State != delivery.Sending || stored.Version != sending.Version || stored.DeliveredAt != nil {
		t.Errorf("delivery published on failed billing handoff: %+v", stored)
	}
	events := deliveries.Events(sending.ID)
	if len(events) == 0 || events[len(events)-1].To != delivery.Sending {
		t.Errorf("delivery event stream published a terminal event: %+v", events)
	}
	if _, exists := meters.Get(sending.JobID); exists {
		t.Errorf("meter record became visible while its reservation was blocked")
	}
	if got := settlements.Outstanding(); got != 1 {
		t.Errorf("outstanding settlements after billing conflict = %d, want 1", got)
	}

	blocker.Rollback()
	completed, err := coordinator.Complete(sending.ID, sending.Version, "settlement-conflict", record)
	if err != nil {
		t.Errorf("retry completion after clearing conflict: %v", err)
	}
	if completed.State != delivery.Delivered || completed.DeliveredAt == nil {
		t.Errorf("retry did not deliver result: %+v", completed)
	}
	if got, exists := meters.Get(sending.JobID); !exists || got.AmountFen != 100 {
		t.Errorf("retry meter record = %+v, exists=%v", got, exists)
	}
	if got := settlements.Outstanding(); got != 0 {
		t.Errorf("outstanding settlements after retry = %d, want 0", got)
	}

	normal := prepareSendingDelivery(t, deliveries, "delivery-normal", "job-normal")
	if err := settlements.Open(settlement.Entry{ID: "settlement-normal", JobID: normal.JobID, Units: 2, RateFen: 30}); err != nil {
		t.Fatalf("open normal settlement: %v", err)
	}
	normalRecord := metering.Record{JobID: normal.JobID, Units: 2, AmountFen: 60}
	completed, err = coordinator.Complete(normal.ID, normal.Version, "settlement-normal", normalRecord)
	if err != nil || completed.State != delivery.Delivered || completed.DeliveredAt == nil {
		t.Errorf("normal billing completion = %+v, err=%v", completed, err)
	}
	if got, exists := meters.Get(normal.JobID); !exists || got.AmountFen != 60 {
		t.Errorf("normal meter record = %+v, exists=%v", got, exists)
	}
	if got := settlements.Outstanding(); got != 0 {
		t.Errorf("outstanding settlements after normal completion = %d, want 0", got)
	}
}

func prepareSendingDelivery(t *testing.T, registry *delivery.Registry, id, jobID string) delivery.Delivery {
	t.Helper()
	artifact := delivery.Artifact{
		Name:     "result.json",
		URI:      "s3://results/" + id,
		Checksum: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Size:     128,
	}
	if err := registry.Create(delivery.Delivery{ID: id, JobID: jobID, AssetID: "asset-" + id, Target: "https://consumer.example/" + id, Artifacts: []delivery.Artifact{artifact}}); err != nil {
		t.Fatalf("create delivery: %v", err)
	}
	ready, err := registry.Validate(id, 1, func(delivery.Artifact) error { return nil })
	if err != nil {
		t.Fatalf("validate delivery: %v", err)
	}
	sending, err := registry.BeginSend(id, ready.Version)
	if err != nil {
		t.Fatalf("begin delivery: %v", err)
	}
	return sending
}

package domain

import (
	"errors"
	"testing"
)

func TestAssetStateMachine(t *testing.T) {
	cases := []struct {
		from, to AssetState
		ok       bool
	}{{AssetDraft, AssetPublished, true}, {AssetPublished, AssetRevoked, true}, {AssetDraft, AssetRevoked, false}, {AssetRevoked, AssetDraft, false}}
	for _, c := range cases {
		if c.from.CanMove(c.to) != c.ok {
			t.Fatalf("transition %v to %v", c.from, c.to)
		}
	}
}
func TestJobStateMachine(t *testing.T) {
	if !JobQueued.CanMove(JobReserved) || !JobReserved.CanMove(JobRunning) || !JobRunning.CanMove(JobSucceeded) {
		t.Fatal("valid path rejected")
	}
	if JobSucceeded.CanMove(JobRunning) {
		t.Fatal("terminal path accepted")
	}
}
func TestValidation(t *testing.T) {
	if ValidateName("") == nil || ValidateName("ok") != nil || ValidateUnits(0) == nil || ValidateUnits(10) != nil {
		t.Fatal("validation mismatch")
	}
	if !errors.Is(ErrConflict, ErrConflict) {
		t.Fatal("sentinel")
	}
}
func TestTerminal(t *testing.T) {
	for _, s := range []JobState{JobSucceeded, JobFailed, JobCancelled} {
		if !s.Terminal() {
			t.Fatal(s)
		}
	}
	if JobRunning.Terminal() {
		t.Fatal("running")
	}
}
func TestDelivery(t *testing.T) {
	if !DeliveryPending.CanMove(DeliveryValidating) || !DeliveryValidating.CanMove(DeliveryReady) || DeliveryReady.CanMove(DeliveryRejected) {
		t.Fatal("delivery flow")
	}
}

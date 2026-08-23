package consent

import (
	"reflect"
	"testing"
	"time"
)

func TestConsentSnapshotsDoNotMutateRegistry(t *testing.T) {
	now := time.Date(2026, 8, 24, 9, 0, 0, 0, time.UTC)
	r := New()
	r.clock = func() time.Time { return now }
	fields := []string{"speed", " lane ", "speed"}
	regions := []string{"yangquan", "yangquan"}
	if err := r.Request(Consent{
		ID: "c", AssetID: "vehicle-feed", RequesterID: "analyst",
		Scope: Scope{Purpose: "traffic-ai", Fields: fields, Regions: regions, StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), MaxRecords: 100},
	}); err != nil {
		t.Fatal(err)
	}
	fields[0] = "gps"
	regions[0] = "other-city"
	approved, err := r.Approve("c", "operator", 1)
	if err != nil {
		t.Fatal(err)
	}
	active, err := r.Activate("c", "operator", approved.Version)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := r.Get("c")
	if !ok || !reflect.DeepEqual(got.Scope.Fields, []string{"lane", "speed"}) || !reflect.DeepEqual(got.Scope.Regions, []string{"yangquan"}) {
		t.Errorf("saved scope changed after request input was reused: %+v", got.Scope)
	}
	if err := r.Authorize("c", "traffic-ai", "yangquan", []string{"speed"}, 5, now); err != nil {
		t.Errorf("original authorization should remain valid: %v", err)
	}
	got.Scope.Fields[0] = "tampered"
	got.Scope.Regions[0] = "outside"
	history := r.History("c")
	if len(history) != 3 {
		t.Fatalf("unexpected history length: %d", len(history))
	}
	history[0].To = Rejected
	history[1].ActorID = "intruder"
	again, ok := r.Get("c")
	if !ok || again.State != Active || !reflect.DeepEqual(again.Scope.Fields, []string{"lane", "speed"}) || !reflect.DeepEqual(again.Scope.Regions, []string{"yangquan"}) {
		t.Errorf("returned consent mutated registry state: %+v", again)
	}
	historyAgain := r.History("c")
	if historyAgain[0].To != Requested || historyAgain[1].ActorID != "operator" {
		t.Errorf("returned history mutated audit records: %+v", historyAgain)
	}
	if _, err := r.Revoke("c", "operator", "request withdrawn", active.Version); err != nil {
		t.Fatalf("normal revoke failed after snapshot checks: %v", err)
	}

	if err := r.Request(Consent{
		ID: "expiring", AssetID: "vehicle-feed", RequesterID: "analyst",
		Scope: Scope{Purpose: "traffic-ai", Fields: []string{"speed"}, Regions: []string{"yangquan"}, StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Minute), MaxRecords: 10},
	}); err != nil {
		t.Fatal(err)
	}
	expiring, err := r.Approve("expiring", "operator", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Activate("expiring", "operator", expiring.Version); err != nil {
		t.Fatal(err)
	}
	expired := r.Expire(now.Add(time.Hour))
	if len(expired) != 1 || expired[0].ID != "expiring" || expired[0].State != Expired {
		t.Fatalf("expiry flow changed: %+v", expired)
	}
}

package metering

import (
	"testing"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/pricing"
)

func TestAcceptedJobKeepsPricingVersionAcrossCatalogChanges(t *testing.T) {
	acceptedAt := time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC)
	completedAt := acceptedAt.Add(7 * time.Hour)
	plan := func(version int, base, rate int64, currency string) pricing.Plan {
		return pricing.Plan{
			ID: "gpu-cross-window", Currency: currency, Timezone: "UTC", Version: version,
			Active: true, EffectiveAt: acceptedAt.Add(-time.Hour), ExpiresAt: acceptedAt.Add(48 * time.Hour),
			BaseFeeFen: base, Bands: []pricing.Band{{Name: "all-day", StartsAt: 0, EndsAt: 24 * time.Hour, RateFen: rate, MultiplierPermille: 1000}},
		}
	}

	// Publishing a new version must not reinterpret a job that was already accepted.
	catalog := pricing.New()
	if err := catalog.Put(plan(1, 100, 10, "CNY")); err != nil {
		t.Fatal(err)
	}
	ref, err := catalog.Accept("gpu-cross-window", acceptedAt)
	if err != nil {
		t.Fatal(err)
	}
	ledger := New()
	if err := ledger.Accept("job-v1", ref); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Put(plan(2, 900, 90, "USD")); err != nil {
		t.Fatal(err)
	}
	old, err := ledger.Complete("job-v1", 10, completedAt, catalog)
	if err != nil {
		t.Fatalf("accepted job should complete after publication: %v", err)
	}
	if old.AmountFen != 200 || old.Units != 10 || old.Currency != "CNY" || old.PlanVersion != 1 {
		t.Fatalf("accepted v1 job charged with the wrong snapshot: %+v", old)
	}

	// Deactivating the accepted version must also leave its in-flight job finishable.
	deactivateCatalog := pricing.New()
	if err := deactivateCatalog.Put(plan(1, 100, 10, "CNY")); err != nil {
		t.Fatal(err)
	}
	deactivateRef, err := deactivateCatalog.Accept("gpu-cross-window", acceptedAt)
	if err != nil {
		t.Fatal(err)
	}
	deactivateLedger := New()
	if err := deactivateLedger.Accept("job-stopped-plan", deactivateRef); err != nil {
		t.Fatal(err)
	}
	if err := deactivateCatalog.Deactivate("gpu-cross-window", 1); err != nil {
		t.Fatal(err)
	}
	deactivated, err := deactivateLedger.Complete("job-stopped-plan", 10, completedAt, deactivateCatalog)
	if err != nil {
		t.Fatalf("deactivated accepted job should still complete: %v", err)
	}
	if deactivated.Currency != "CNY" || deactivated.PlanVersion != 1 || deactivated.AmountFen != 200 {
		t.Fatalf("deactivated job lost its accepted pricing: %+v", deactivated)
	}

	// New work after publication must use the new version rather than a global old snapshot.
	newRef, err := catalog.Accept("gpu-cross-window", acceptedAt)
	if err != nil {
		t.Fatal(err)
	}
	newLedger := New()
	if err := newLedger.Accept("job-v2", newRef); err != nil {
		t.Fatal(err)
	}
	newRecord, err := newLedger.Complete("job-v2", 10, completedAt, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if newRecord.AmountFen != 1800 || newRecord.Currency != "USD" || newRecord.PlanVersion != 2 {
		t.Fatalf("new v2 job did not use the new price: %+v", newRecord)
	}
}

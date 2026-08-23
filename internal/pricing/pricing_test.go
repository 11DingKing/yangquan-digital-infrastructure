package pricing

import (
	"testing"
	"time"
)

func plan(now time.Time) Plan {
	return Plan{ID: "standard", Currency: "CNY", Timezone: "Asia/Shanghai", BaseFeeFen: 100, Version: 1, Active: true, EffectiveAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), Bands: []Band{{Name: "night", StartsAt: 0, EndsAt: 8 * time.Hour, RateFen: 2, MultiplierPermille: 800}, {Name: "day", StartsAt: 8 * time.Hour, EndsAt: 24 * time.Hour, RateFen: 2, MultiplierPermille: 1200}}}
}
func TestPricing(t *testing.T) {
	now := time.Now()
	c := New()
	if c.Put(plan(now)) != nil {
		t.Fatal("put")
	}
	charge, e := c.Calculate("standard", 10, now)
	if e != nil {
		t.Fatal(e)
	}
	if charge.TotalFen <= 100 || charge.Band == "" {
		t.Fatal(charge)
	}
}
func TestPricingVersions(t *testing.T) {
	now := time.Now()
	c := New()
	p := plan(now)
	_ = c.Put(p)
	p.Version = 3
	if c.Put(p) == nil {
		t.Fatal("gap")
	}
	p.Version = 2
	if c.Put(p) != nil {
		t.Fatal("next")
	}
	if c.Deactivate(p.ID, 1) == nil || c.Deactivate(p.ID, 2) != nil {
		t.Fatal("deactivate")
	}
}
func TestPricingValidation(t *testing.T) {
	now := time.Now()
	c := New()
	if c.Put(Plan{}) == nil {
		t.Fatal("empty")
	}
	p := plan(now)
	p.Bands = append(p.Bands, Band{Name: "overlap", StartsAt: time.Hour, EndsAt: 2 * time.Hour, RateFen: 1, MultiplierPermille: 1000})
	if c.Put(p) == nil {
		t.Fatal("overlap")
	}
}

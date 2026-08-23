package consent

import (
	"testing"
	"time"
)

func TestConsentLifecycle(t *testing.T) {
	now := time.Now()
	r := New()
	r.clock = func() time.Time { return now }
	c := Consent{ID: "c", AssetID: "a", RequesterID: "u", Scope: Scope{Purpose: "traffic-ai", Fields: []string{"speed", "speed", "lane"}, Regions: []string{"yangquan"}, StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), MaxRecords: 100}}
	if r.Request(c) != nil {
		t.Fatal("request")
	}
	approved, e := r.Approve("c", "operator", 1)
	if e != nil {
		t.Fatal(e)
	}
	active, e := r.Activate("c", "operator", approved.Version)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Authorize("c", "traffic-ai", "yangquan", []string{"lane", "speed"}, 90, now); e != nil {
		t.Fatal(e)
	}
	if _, e = r.Revoke("c", "operator", "request withdrawn", active.Version); e != nil {
		t.Fatal(e)
	}
	if len(r.History("c")) != 4 {
		t.Fatal(r.History("c"))
	}
}
func TestConsentBoundaries(t *testing.T) {
	now := time.Now()
	r := New()
	r.clock = func() time.Time { return now }
	c := Consent{ID: "c", AssetID: "a", RequesterID: "u", Scope: Scope{Purpose: "p", Fields: []string{"f"}, Regions: []string{"r"}, StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Hour), MaxRecords: 10}}
	_ = r.Request(c)
	a, _ := r.Approve("c", "op", 1)
	_, _ = r.Activate("c", "op", a.Version)
	for _, e := range []error{r.Authorize("c", "other", "r", []string{"f"}, 1, now), r.Authorize("c", "p", "other", []string{"f"}, 1, now), r.Authorize("c", "p", "r", []string{"other"}, 1, now), r.Authorize("c", "p", "r", []string{"f"}, 11, now)} {
		if e == nil {
			t.Fatal("boundary accepted")
		}
	}
}
func TestConsentExpiry(t *testing.T) {
	now := time.Now()
	r := New()
	r.clock = func() time.Time { return now }
	c := Consent{ID: "c", AssetID: "a", RequesterID: "u", Scope: Scope{Purpose: "p", Fields: []string{"f"}, Regions: []string{"r"}, StartsAt: now.Add(-time.Hour), ExpiresAt: now.Add(time.Minute), MaxRecords: 1}}
	_ = r.Request(c)
	a, _ := r.Approve("c", "op", 1)
	_, _ = r.Activate("c", "op", a.Version)
	expired := r.Expire(now.Add(time.Hour))
	if len(expired) != 1 || expired[0].State != Expired {
		t.Fatal(expired)
	}
}
func TestConsentValidation(t *testing.T) {
	r := New()
	if r.Request(Consent{}) == nil {
		t.Fatal("empty")
	}
	now := time.Now()
	bad := Consent{ID: "c", AssetID: "a", RequesterID: "u", Scope: Scope{Purpose: "p", Fields: []string{"f"}, Regions: []string{"r"}, StartsAt: now, ExpiresAt: now, MaxRecords: 1}}
	if r.Request(bad) == nil {
		t.Fatal("window")
	}
}

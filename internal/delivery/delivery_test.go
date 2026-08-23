package delivery

import (
	"errors"
	"testing"
)

func artifact() Artifact {
	return Artifact{Name: "result", URI: "s3://bucket/result", Checksum: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Size: 10}
}
func TestDeliveryLifecycle(t *testing.T) {
	r := New()
	if r.Create(Delivery{ID: "d", JobID: "j", AssetID: "a", Target: "https://consumer", Artifacts: []Artifact{artifact()}}) != nil {
		t.Fatal("create")
	}
	d, e := r.Validate("d", 1, func(Artifact) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	d, e = r.BeginSend("d", d.Version)
	if e != nil {
		t.Fatal(e)
	}
	d, e = r.Complete("d", d.Version)
	if e != nil || d.State != Delivered || d.DeliveredAt == nil {
		t.Fatal(d, e)
	}
	if len(r.Events("d")) != 5 {
		t.Fatal(r.Events("d"))
	}
}
func TestDeliveryRetry(t *testing.T) {
	r := New()
	_ = r.Create(Delivery{ID: "d", JobID: "j", AssetID: "a", Target: "https://consumer", Artifacts: []Artifact{artifact()}})
	d, _ := r.Validate("d", 1, func(Artifact) error { return nil })
	d, _ = r.BeginSend("d", d.Version)
	d, e := r.Fail("d", d.Version, errors.New("gateway"), true)
	if e != nil || d.State != Ready {
		t.Fatal(d, e)
	}
	if len(r.Pending(10)) != 1 {
		t.Fatal("pending")
	}
}
func TestDeliveryReject(t *testing.T) {
	r := New()
	_ = r.Create(Delivery{ID: "d", JobID: "j", AssetID: "a", Target: "https://consumer", Artifacts: []Artifact{artifact()}})
	d, e := r.Validate("d", 1, func(Artifact) error { return errors.New("checksum") })
	if e != nil || d.State != Rejected {
		t.Fatal(d, e)
	}
}
func TestDeliveryValidation(t *testing.T) {
	r := New()
	if r.Create(Delivery{}) == nil {
		t.Fatal("empty")
	}
	if r.Create(Delivery{ID: "d", JobID: "j", AssetID: "a", Target: "http://unsafe", Artifacts: []Artifact{artifact()}}) == nil {
		t.Fatal("unsafe")
	}
}

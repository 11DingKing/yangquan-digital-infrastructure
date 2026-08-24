package privacy

import "testing"

func TestRegistryAppliesPolicy(t *testing.T) {
	r := NewRegistry()
	p := Policy{ID: "road-events", Classification: Sensitive, Version: 1, Active: true, Rules: []Rule{{Field: "plate", Method: "mask"}, {Field: "phone", Method: "drop"}, {Field: "driver", Method: "hash"}}}
	if err := r.Put(p); err != nil {
		t.Fatal(err)
	}
	result, err := r.Apply("road-events", Record{"plate": "晋C12345", "phone": "123", "driver": "operator", "speed": "40"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Record["plate"] == "晋C12345" || result.Record["phone"] != "" || len(result.Record["driver"]) != 64 {
		t.Fatal(result)
	}
	if len(result.Redactions) != 3 || len(result.Digest) != 64 {
		t.Fatal(result)
	}
}

func TestRegistryVersions(t *testing.T) {
	r := NewRegistry()
	base := Policy{ID: "p", Classification: Internal, Version: 1, Active: true, Rules: []Rule{{Field: "x", Method: "drop"}}}
	if err := r.Put(base); err != nil {
		t.Fatal(err)
	}
	base.Version = 3
	if err := r.Put(base); err == nil {
		t.Fatal("version gap accepted")
	}
	base.Version = 2
	if err := r.Put(base); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Deactivate("p", 1); err == nil {
		t.Fatal("stale deactivate")
	}
	if _, err := r.Deactivate("p", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Apply("p", Record{"x": "y"}); err == nil {
		t.Fatal("inactive policy applied")
	}
}

func TestRegistryRejectsInvalidRules(t *testing.T) {
	r := NewRegistry()
	cases := []Policy{
		{},
		{ID: "x", Classification: "unknown", Version: 1},
		{ID: "x", Classification: Sensitive, Version: 1},
		{ID: "x", Classification: Sensitive, Version: 1, Rules: []Rule{{Field: "a", Method: "copy"}}},
		{ID: "x", Classification: Sensitive, Version: 1, Rules: []Rule{{Field: "a", Method: "drop"}, {Field: "a", Method: "hash"}}},
	}
	for _, item := range cases {
		if r.Put(item) == nil {
			t.Fatalf("accepted %+v", item)
		}
	}
}

func TestResultIsolation(t *testing.T) {
	r := NewRegistry()
	p := Policy{ID: "p", Classification: Public, Version: 1, Active: true}
	if err := r.Put(p); err != nil {
		t.Fatal(err)
	}
	in := Record{"x": "one"}
	result, err := r.Apply("p", in)
	if err != nil {
		t.Fatal(err)
	}
	result.Record["x"] = "changed"
	if in["x"] != "one" {
		t.Fatal("input mutated")
	}
	a, _ := r.Apply("p", Record{"b": "2", "a": "1"})
	b, _ := r.Apply("p", Record{"a": "1", "b": "2"})
	if a.Digest != b.Digest {
		t.Fatal("digest depends on map order")
	}
}

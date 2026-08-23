package privacy

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/batch"
)

type policyUpdateSource struct {
	registry  *Registry
	firstRead chan struct{}
	release   chan struct{}
	calls     atomic.Int32
}

func (s *policyUpdateSource) Get(id string) (Policy, bool) {
	if s.calls.Add(1) == 1 {
		policy, ok := s.registry.Get(id)
		close(s.firstRead)
		return policy, ok
	}
	<-s.release
	return s.registry.Get(id)
}

func TestPrivacyBatchKeepsStartingPolicyVersion(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Put(Policy{
		ID: "vehicle-events", Classification: Sensitive, Version: 1, Active: true,
		Rules: []Rule{{Field: "plate", Method: "mask", Replacement: "masked"}},
	}); err != nil {
		t.Fatal(err)
	}

	source := &policyUpdateSource{
		registry: registry, firstRead: make(chan struct{}), release: make(chan struct{}),
	}
	exporter := NewBatchExporter(source, batch.New())
	records := []BatchRecord{
		{ID: "event-1", Record: Record{"plate": "晋C10001", "speed": "41"}},
		{ID: "event-2", Record: Record{"plate": "晋C10002", "speed": "42"}},
	}
	type exportOutcome struct {
		export BatchExport
		err    error
	}
	done := make(chan exportOutcome, 1)
	go func() {
		export, err := exporter.Export(context.Background(), "artifact-current", "vehicle-events", records)
		done <- exportOutcome{export: export, err: err}
	}()

	<-source.firstRead
	if err := registry.Put(Policy{
		ID: "vehicle-events", Classification: Sensitive, Version: 2, Active: true,
		Rules: []Rule{{Field: "plate", Method: "drop"}},
	}); err != nil {
		t.Fatal(err)
	}
	close(source.release)
	current := <-done
	if current.err != nil {
		t.Fatal(current.err)
	}
	if current.export.Batch.State != batch.Completed {
		t.Errorf("current batch state = %s, want completed", current.export.Batch.State)
	}
	if len(current.export.Results) != 2 {
		t.Fatalf("current batch returned %d results, want 2", len(current.export.Results))
	}
	for i, result := range current.export.Results {
		if result.Version != 1 {
			t.Errorf("current result %d used policy version %d, want starting version 1", i, result.Version)
		}
		if got := result.Record["plate"]; got != "masked" {
			t.Errorf("current result %d plate = %q, want v1 mask", i, got)
		}
	}

	future, err := NewBatchExporter(registry, batch.New()).Export(
		context.Background(), "artifact-future", "vehicle-events", records,
	)
	if err != nil {
		t.Fatal(err)
	}
	for i, result := range future.Results {
		if result.Version != 2 {
			t.Errorf("future result %d used policy version %d, want 2", i, result.Version)
		}
		if _, exists := result.Record["plate"]; exists {
			t.Errorf("future result %d retained plate under v2 drop rule", i)
		}
	}

	single, err := registry.Apply("vehicle-events", Record{"plate": "晋C10003"})
	if err != nil {
		t.Fatal(err)
	}
	if single.Version != 2 {
		t.Errorf("single apply used policy version %d, want 2", single.Version)
	}
	if _, exists := single.Record["plate"]; exists {
		t.Error("single apply retained plate under active v2 drop rule")
	}
}

package privacy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/batch"
)

type Classification string

const (
	Public     Classification = "public"
	Internal   Classification = "internal"
	Sensitive  Classification = "sensitive"
	Restricted Classification = "restricted"
)

type Rule struct {
	Field       string
	Method      string
	Replacement string
}

type Policy struct {
	ID             string
	Classification Classification
	Rules          []Rule
	Version        int
	Active         bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Record map[string]string

type Result struct {
	Record     Record
	PolicyID   string
	Version    int
	Digest     string
	Redactions []string
	AppliedAt  time.Time
}

type PolicySource interface {
	Get(id string) (Policy, bool)
}

type BatchRecord struct {
	ID     string
	Record Record
}

type BatchExport struct {
	Batch   batch.Batch
	Results []Result
}

type BatchExporter struct {
	source    PolicySource
	processor *batch.Processor
}

func NewBatchExporter(source PolicySource, processor *batch.Processor) *BatchExporter {
	return &BatchExporter{source: source, processor: processor}
}

type Registry struct {
	mu       sync.RWMutex
	policies map[string]Policy
}

func NewRegistry() *Registry {
	return &Registry{policies: make(map[string]Policy)}
}

func (r *Registry) Put(policy Policy) error {
	if strings.TrimSpace(policy.ID) == "" {
		return errors.New("policy id is required")
	}
	if !validClassification(policy.Classification) {
		return fmt.Errorf("unknown classification %q", policy.Classification)
	}
	if len(policy.Rules) == 0 && policy.Classification != Public {
		return errors.New("non-public policy requires rules")
	}
	seen := make(map[string]struct{}, len(policy.Rules))
	for _, rule := range policy.Rules {
		if strings.TrimSpace(rule.Field) == "" {
			return errors.New("rule field is required")
		}
		if rule.Method != "drop" && rule.Method != "mask" && rule.Method != "hash" {
			return fmt.Errorf("unsupported redaction method %q", rule.Method)
		}
		if _, ok := seen[rule.Field]; ok {
			return fmt.Errorf("duplicate rule for %s", rule.Field)
		}
		seen[rule.Field] = struct{}{}
	}
	now := time.Now().UTC()
	r.mu.Lock()
	defer r.mu.Unlock()
	if current, ok := r.policies[policy.ID]; ok {
		if policy.Version != current.Version+1 {
			return errors.New("policy version conflict")
		}
		policy.CreatedAt = current.CreatedAt
	} else {
		if policy.Version != 1 {
			return errors.New("first policy version must be one")
		}
		policy.CreatedAt = now
	}
	policy.UpdatedAt = now
	policy.Rules = append([]Rule(nil), policy.Rules...)
	r.policies[policy.ID] = policy
	return nil
}

func (r *Registry) Get(id string) (Policy, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	policy, ok := r.policies[id]
	policy.Rules = append([]Rule(nil), policy.Rules...)
	return policy, ok
}

func (r *Registry) Deactivate(id string, expectedVersion int) (Policy, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	policy, ok := r.policies[id]
	if !ok {
		return Policy{}, errors.New("policy not found")
	}
	if policy.Version != expectedVersion {
		return Policy{}, errors.New("policy version conflict")
	}
	policy.Active = false
	policy.Version++
	policy.UpdatedAt = time.Now().UTC()
	r.policies[id] = policy
	return policy, nil
}

func (r *Registry) Apply(id string, input Record) (Result, error) {
	policy, ok := r.Get(id)
	if !ok {
		return Result{}, errors.New("policy not found")
	}
	return applyPolicy(policy, input)
}

func (e *BatchExporter) Export(ctx context.Context, batchID, policyID string, records []BatchRecord) (BatchExport, error) {
	if e == nil || e.source == nil || e.processor == nil {
		return BatchExport{}, errors.New("batch exporter is not configured")
	}
	ids := make([]string, len(records))
	positions := make(map[string]int, len(records))
	for i, record := range records {
		if strings.TrimSpace(record.ID) == "" {
			return BatchExport{}, fmt.Errorf("record %d requires id", i)
		}
		if _, exists := positions[record.ID]; exists {
			return BatchExport{}, fmt.Errorf("duplicate record id %q", record.ID)
		}
		ids[i] = record.ID
		positions[record.ID] = i
	}
	results := make([]Result, len(records))
	processed, err := e.processor.Process(ctx, batchID, ids, func(_ context.Context, recordID string) error {
		policy, ok := e.source.Get(policyID)
		if !ok {
			return errors.New("policy not found")
		}
		position := positions[recordID]
		result, err := applyPolicy(policy, records[position].Record)
		if err == nil {
			results[position] = result
		}
		return err
	})
	if err != nil {
		return BatchExport{}, err
	}
	return BatchExport{Batch: processed, Results: results}, nil
}

func applyPolicy(policy Policy, input Record) (Result, error) {
	if !policy.Active {
		return Result{}, errors.New("policy is inactive")
	}
	out := make(Record, len(input))
	for key, value := range input {
		out[key] = value
	}
	redactions := make([]string, 0, len(policy.Rules))
	for _, rule := range policy.Rules {
		value, exists := out[rule.Field]
		if !exists {
			continue
		}
		switch rule.Method {
		case "drop":
			delete(out, rule.Field)
		case "mask":
			out[rule.Field] = mask(value, rule.Replacement)
		case "hash":
			digest := sha256.Sum256([]byte(value))
			out[rule.Field] = hex.EncodeToString(digest[:])
		}
		redactions = append(redactions, rule.Field)
	}
	sort.Strings(redactions)
	return Result{
		Record: out, PolicyID: policy.ID, Version: policy.Version,
		Digest: digestRecord(out), Redactions: redactions, AppliedAt: time.Now().UTC(),
	}, nil
}

func mask(value, replacement string) string {
	if replacement != "" {
		return replacement
	}
	runes := []rune(value)
	if len(runes) <= 2 {
		return strings.Repeat("*", len(runes))
	}
	return string(runes[0]) + strings.Repeat("*", len(runes)-2) + string(runes[len(runes)-1])
}

func digestRecord(record Record) string {
	keys := make([]string, 0, len(record))
	for key := range record {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, key := range keys {
		h.Write([]byte(key))
		h.Write([]byte{0})
		h.Write([]byte(record[key]))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func validClassification(value Classification) bool {
	return value == Public || value == Internal || value == Sensitive || value == Restricted
}

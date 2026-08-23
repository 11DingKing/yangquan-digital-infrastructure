package consent

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type State string

const (
	Requested State = "requested"
	Approved  State = "approved"
	Active    State = "active"
	Revoked   State = "revoked"
	Expired   State = "expired"
	Rejected  State = "rejected"
)

type Scope struct {
	Purpose    string
	Fields     []string
	Regions    []string
	StartsAt   time.Time
	ExpiresAt  time.Time
	MaxRecords int64
}

type Consent struct {
	ID, AssetID, RequesterID, ApproverID string
	State                                State
	Scope                                Scope
	Version                              int
	CreatedAt, UpdatedAt                 time.Time
	Reason                               string
}

type Event struct {
	ConsentID string
	From, To  State
	ActorID   string
	Reason    string
	At        time.Time
	Version   int
}

type Registry struct {
	mu      sync.RWMutex
	items   map[string]Consent
	history map[string][]Event
	clock   func() time.Time
}

func New() *Registry {
	return &Registry{items: make(map[string]Consent), history: make(map[string][]Event), clock: time.Now}
}

func (r *Registry) Request(item Consent) error {
	if strings.TrimSpace(item.ID) == "" || item.AssetID == "" || item.RequesterID == "" {
		return errors.New("consent identity is incomplete")
	}
	if err := validateScope(item.Scope); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.items[item.ID]; exists {
		return errors.New("consent already exists")
	}
	now := r.clock().UTC()
	item.State = Requested
	item.Version = 1
	item.CreatedAt = now
	item.UpdatedAt = now
	item.Scope.Fields = unique(item.Scope.Fields)
	item.Scope.Regions = unique(item.Scope.Regions)
	r.items[item.ID] = item
	r.history[item.ID] = append(r.history[item.ID], Event{ConsentID: item.ID, To: Requested, ActorID: item.RequesterID, At: now, Version: 1})
	return nil
}

func (r *Registry) Approve(id, actor string, expectedVersion int) (Consent, error) {
	return r.transition(id, actor, expectedVersion, Approved, "")
}

func (r *Registry) Activate(id, actor string, expectedVersion int) (Consent, error) {
	return r.transition(id, actor, expectedVersion, Active, "")
}

func (r *Registry) Reject(id, actor, reason string, expectedVersion int) (Consent, error) {
	if strings.TrimSpace(reason) == "" {
		return Consent{}, errors.New("rejection reason required")
	}
	return r.transition(id, actor, expectedVersion, Rejected, reason)
}

func (r *Registry) Revoke(id, actor, reason string, expectedVersion int) (Consent, error) {
	if strings.TrimSpace(reason) == "" {
		return Consent{}, errors.New("revocation reason required")
	}
	return r.transition(id, actor, expectedVersion, Revoked, reason)
}

func (r *Registry) transition(id, actor string, expectedVersion int, next State, reason string) (Consent, error) {
	if actor == "" {
		return Consent{}, errors.New("actor required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.items[id]
	if !ok {
		return Consent{}, errors.New("consent not found")
	}
	if item.Version != expectedVersion {
		return Consent{}, errors.New("consent version conflict")
	}
	if !allowed(item.State, next) {
		return Consent{}, fmt.Errorf("cannot move consent from %s to %s", item.State, next)
	}
	if next == Active {
		now := r.clock()
		if now.Before(item.Scope.StartsAt) || !now.Before(item.Scope.ExpiresAt) {
			return Consent{}, errors.New("consent scope is outside its effective window")
		}
	}
	previous := item.State
	item.State = next
	item.Version++
	item.UpdatedAt = r.clock().UTC()
	item.Reason = reason
	if next == Approved {
		item.ApproverID = actor
	}
	r.items[id] = item
	r.history[id] = append(r.history[id], Event{ConsentID: id, From: previous, To: next, ActorID: actor, Reason: reason, At: item.UpdatedAt, Version: item.Version})
	return clone(item), nil
}

func (r *Registry) Get(id string) (Consent, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.items[id]
	return clone(item), ok
}

func (r *Registry) History(id string) []Event {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Event(nil), r.history[id]...)
}

func (r *Registry) Authorize(id, purpose, region string, fields []string, records int64, now time.Time) error {
	item, ok := r.Get(id)
	if !ok {
		return errors.New("consent not found")
	}
	if item.State != Active {
		return errors.New("consent is not active")
	}
	if now.Before(item.Scope.StartsAt) || !now.Before(item.Scope.ExpiresAt) {
		return errors.New("consent expired")
	}
	if purpose != item.Scope.Purpose {
		return errors.New("purpose does not match consent")
	}
	if records < 0 || records > item.Scope.MaxRecords {
		return errors.New("record limit exceeded")
	}
	if !contains(item.Scope.Regions, region) {
		return errors.New("region is outside consent")
	}
	for _, field := range fields {
		if !contains(item.Scope.Fields, field) {
			return fmt.Errorf("field %s is outside consent", field)
		}
	}
	return nil
}

func (r *Registry) Expire(now time.Time) []Consent {
	r.mu.Lock()
	defer r.mu.Unlock()
	expired := make([]Consent, 0)
	for id, item := range r.items {
		if (item.State == Active || item.State == Approved) && !now.Before(item.Scope.ExpiresAt) {
			previous := item.State
			item.State = Expired
			item.Version++
			item.UpdatedAt = now.UTC()
			r.items[id] = item
			r.history[id] = append(r.history[id], Event{ConsentID: id, From: previous, To: Expired, ActorID: "system", Reason: "effective window elapsed", At: now.UTC(), Version: item.Version})
			expired = append(expired, clone(item))
		}
	}
	sort.Slice(expired, func(i, j int) bool { return expired[i].ID < expired[j].ID })
	return expired
}

func validateScope(scope Scope) error {
	if strings.TrimSpace(scope.Purpose) == "" {
		return errors.New("scope purpose required")
	}
	if len(scope.Fields) == 0 || len(scope.Regions) == 0 {
		return errors.New("scope fields and regions required")
	}
	if scope.StartsAt.IsZero() || !scope.ExpiresAt.After(scope.StartsAt) {
		return errors.New("invalid consent window")
	}
	if scope.MaxRecords <= 0 {
		return errors.New("record limit must be positive")
	}
	return nil
}

func allowed(from, to State) bool {
	switch from {
	case Requested:
		return to == Approved || to == Rejected
	case Approved:
		return to == Active || to == Revoked
	case Active:
		return to == Revoked
	default:
		return false
	}
}

func unique(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func contains(values []string, target string) bool {
	index := sort.SearchStrings(values, target)
	return index < len(values) && values[index] == target
}

func clone(item Consent) Consent {
	item.Scope.Fields = append([]string(nil), item.Scope.Fields...)
	item.Scope.Regions = append([]string(nil), item.Scope.Regions...)
	return item
}

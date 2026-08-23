package delivery

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/metering"
	"github.com/11DingKing/yangquan-digital-infrastructure/internal/settlement"
)

type State string

const (
	Pending    State = "pending"
	Validating State = "validating"
	Ready      State = "ready"
	Sending    State = "sending"
	Delivered  State = "delivered"
	Rejected   State = "rejected"
	Failed     State = "failed"
	Cancelled  State = "cancelled"
)

type Artifact struct {
	Name, URI, Checksum string
	Size                int64
}
type Delivery struct {
	ID, JobID, AssetID, Target string
	State                      State
	Artifacts                  []Artifact
	Version, Attempts          int
	LastError                  string
	CreatedAt, UpdatedAt       time.Time
	DeliveredAt                *time.Time
}
type Event struct {
	DeliveryID string
	From, To   State
	Message    string
	At         time.Time
	Version    int
}
type Registry struct {
	mu     sync.Mutex
	items  map[string]Delivery
	events map[string][]Event
	clock  func() time.Time
}

type BillingCoordinator struct {
	deliveries  *Registry
	metering    *metering.Ledger
	settlements *settlement.Ledger
}

func NewBillingCoordinator(deliveries *Registry, meters *metering.Ledger, settlements *settlement.Ledger) *BillingCoordinator {
	return &BillingCoordinator{deliveries: deliveries, metering: meters, settlements: settlements}
}

func (c *BillingCoordinator) Complete(id string, version int, settlementID string, record metering.Record) (Delivery, error) {
	delivery, err := c.deliveries.Complete(id, version)
	if err != nil {
		return Delivery{}, err
	}
	meterReservation, err := c.metering.Prepare(record)
	if err != nil {
		return Delivery{}, fmt.Errorf("prepare usage record: %w", err)
	}
	settlementReservation, err := c.settlements.PrepareClose(settlementID)
	if err != nil {
		meterReservation.Rollback()
		return Delivery{}, fmt.Errorf("prepare settlement close: %w", err)
	}
	meterReservation.Commit()
	settlementReservation.Commit()
	return delivery, nil
}

func New() *Registry {
	return &Registry{items: make(map[string]Delivery), events: make(map[string][]Event), clock: time.Now}
}
func (r *Registry) Create(d Delivery) error {
	if d.ID == "" || d.JobID == "" || d.AssetID == "" || d.Target == "" {
		return errors.New("delivery identity required")
	}
	if !strings.HasPrefix(d.Target, "https://") {
		return errors.New("delivery target must use https")
	}
	if len(d.Artifacts) == 0 {
		return errors.New("delivery artifacts required")
	}
	names := map[string]bool{}
	for _, a := range d.Artifacts {
		if a.Name == "" || a.URI == "" || len(a.Checksum) != 64 || a.Size <= 0 {
			return errors.New("invalid artifact")
		}
		if names[a.Name] {
			return errors.New("duplicate artifact")
		}
		names[a.Name] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[d.ID]; ok {
		return errors.New("delivery exists")
	}
	now := r.clock().UTC()
	d.State = Pending
	d.Version = 1
	d.CreatedAt = now
	d.UpdatedAt = now
	d.Artifacts = append([]Artifact(nil), d.Artifacts...)
	r.items[d.ID] = d
	r.events[d.ID] = append(r.events[d.ID], Event{DeliveryID: d.ID, To: Pending, At: now, Version: 1})
	return nil
}
func (r *Registry) Validate(id string, version int, fn func(Artifact) error) (Delivery, error) {
	r.mu.Lock()
	d, ok := r.items[id]
	if !ok {
		r.mu.Unlock()
		return Delivery{}, errors.New("delivery missing")
	}
	if d.State != Pending || d.Version != version {
		r.mu.Unlock()
		return Delivery{}, errors.New("delivery conflict")
	}
	d = r.moveLocked(d, Validating, "")
	r.items[id] = d
	r.mu.Unlock()
	for _, a := range d.Artifacts {
		if e := fn(a); e != nil {
			return r.reject(id, d.Version, e.Error())
		}
	}
	return r.move(id, Validating, Ready, d.Version, "")
}
func (r *Registry) BeginSend(id string, version int) (Delivery, error) {
	d, e := r.move(id, Ready, Sending, version, "")
	if e == nil {
		r.mu.Lock()
		d = r.items[id]
		d.Attempts++
		r.items[id] = d
		r.mu.Unlock()
	}
	return d, e
}
func (r *Registry) Complete(id string, version int) (Delivery, error) {
	d, e := r.move(id, Sending, Delivered, version, "")
	if e != nil {
		return d, e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d = r.items[id]
	now := r.clock().UTC()
	d.DeliveredAt = &now
	r.items[id] = d
	return clone(d), nil
}
func (r *Registry) Fail(id string, version int, err error, retryable bool) (Delivery, error) {
	if err == nil {
		return Delivery{}, errors.New("failure requires error")
	}
	next := Failed
	if retryable {
		next = Ready
	}
	return r.move(id, Sending, next, version, err.Error())
}
func (r *Registry) Cancel(id string, version int, reason string) (Delivery, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.items[id]
	if !ok {
		return Delivery{}, errors.New("delivery missing")
	}
	if d.Version != version || (d.State != Pending && d.State != Ready && d.State != Failed) {
		return Delivery{}, errors.New("delivery conflict")
	}
	if strings.TrimSpace(reason) == "" {
		return Delivery{}, errors.New("cancellation reason required")
	}
	d = r.moveLocked(d, Cancelled, reason)
	r.items[id] = d
	return clone(d), nil
}
func (r *Registry) Get(id string) (Delivery, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.items[id]
	return clone(d), ok
}
func (r *Registry) Events(id string) []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events[id]...)
}
func (r *Registry) Pending(limit int) []Delivery {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Delivery{}
	for _, d := range r.items {
		if d.State == Ready || d.State == Failed {
			out = append(out, clone(d))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.Before(out[j].UpdatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}
func (r *Registry) Wait(ctx context.Context, id string, terminal State) (Delivery, error) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		if d, ok := r.Get(id); ok && d.State == terminal {
			return d, nil
		}
		select {
		case <-ctx.Done():
			return Delivery{}, ctx.Err()
		case <-ticker.C:
		}
	}
}
func (r *Registry) reject(id string, version int, message string) (Delivery, error) {
	return r.move(id, Validating, Rejected, version, message)
}
func (r *Registry) move(id string, from, to State, version int, message string) (Delivery, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d, ok := r.items[id]
	if !ok {
		return Delivery{}, errors.New("delivery missing")
	}
	if d.State != from || d.Version != version {
		return Delivery{}, errors.New("delivery conflict")
	}
	d = r.moveLocked(d, to, message)
	r.items[id] = d
	return clone(d), nil
}
func (r *Registry) moveLocked(d Delivery, to State, message string) Delivery {
	from := d.State
	d.State = to
	d.Version++
	d.UpdatedAt = r.clock().UTC()
	d.LastError = message
	r.events[d.ID] = append(r.events[d.ID], Event{DeliveryID: d.ID, From: from, To: to, Message: message, At: d.UpdatedAt, Version: d.Version})
	return d
}
func clone(d Delivery) Delivery { d.Artifacts = append([]Artifact(nil), d.Artifacts...); return d }

var _ = fmt.Sprintf

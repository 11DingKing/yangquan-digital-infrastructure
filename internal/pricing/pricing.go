package pricing

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Band struct {
	Name               string
	StartsAt, EndsAt   time.Duration
	RateFen            int64
	MultiplierPermille int64
}
type Plan struct {
	ID, Currency, Timezone string
	Bands                  []Band
	BaseFeeFen             int64
	Version                int
	Active                 bool
	EffectiveAt, ExpiresAt time.Time
}
type Charge struct {
	PlanID                            string
	Currency                          string
	PlanVersion                       int
	Units                             int64
	BaseFeeFen, UsageFeeFen, TotalFen int64
	Band                              string
	CalculatedAt                      time.Time
}

// QuoteRef identifies the pricing plan selected when a job is accepted.
// The metering layer keeps this reference until the job completes.
type QuoteRef struct {
	PlanID string
}
type Catalog struct {
	mu    sync.RWMutex
	plans map[string]Plan
}

func New() *Catalog { return &Catalog{plans: make(map[string]Plan)} }
func (c *Catalog) Put(p Plan) error {
	if p.ID == "" || p.Currency == "" || p.Timezone == "" || len(p.Bands) == 0 {
		return errors.New("pricing plan fields required")
	}
	if !p.ExpiresAt.After(p.EffectiveAt) || p.BaseFeeFen < 0 {
		return errors.New("invalid pricing period")
	}
	seen := map[string]bool{}
	for _, b := range p.Bands {
		if b.Name == "" || b.RateFen < 0 || b.MultiplierPermille <= 0 || b.StartsAt < 0 || b.EndsAt <= b.StartsAt || b.EndsAt > 24*time.Hour {
			return errors.New("invalid pricing band")
		}
		if seen[b.Name] {
			return errors.New("duplicate pricing band")
		}
		seen[b.Name] = true
	}
	for i, a := range p.Bands {
		for j, b := range p.Bands {
			if i < j && a.StartsAt < b.EndsAt && b.StartsAt < a.EndsAt {
				return fmt.Errorf("bands %s and %s overlap", a.Name, b.Name)
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.plans[p.ID]; ok && p.Version != old.Version+1 {
		return errors.New("pricing version conflict")
	}
	if _, ok := c.plans[p.ID]; !ok && p.Version != 1 {
		return errors.New("first pricing version must be one")
	}
	p.Bands = append([]Band(nil), p.Bands...)
	sort.Slice(p.Bands, func(i, j int) bool { return p.Bands[i].StartsAt < p.Bands[j].StartsAt })
	c.plans[p.ID] = p
	return nil
}
func (c *Catalog) Get(id string) (Plan, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.plans[id]
	p.Bands = append([]Band(nil), p.Bands...)
	return p, ok
}

// Accept validates that a plan can be used for a new job at the supplied time.
func (c *Catalog) Accept(id string, at time.Time) (QuoteRef, error) {
	p, ok := c.Get(id)
	if !ok {
		return QuoteRef{}, errors.New("pricing plan missing")
	}
	if !p.Active || at.Before(p.EffectiveAt) || !at.Before(p.ExpiresAt) {
		return QuoteRef{}, errors.New("pricing plan inactive")
	}
	return QuoteRef{PlanID: p.ID}, nil
}
func (c *Catalog) Calculate(id string, units int64, at time.Time) (Charge, error) {
	p, ok := c.Get(id)
	if !ok {
		return Charge{}, errors.New("pricing plan missing")
	}
	if !p.Active || at.Before(p.EffectiveAt) || !at.Before(p.ExpiresAt) {
		return Charge{}, errors.New("pricing plan inactive")
	}
	if units <= 0 {
		return Charge{}, errors.New("units must be positive")
	}
	loc, e := time.LoadLocation(p.Timezone)
	if e != nil {
		return Charge{}, e
	}
	local := at.In(loc)
	offset := time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute + time.Duration(local.Second())*time.Second
	var chosen *Band
	for i := range p.Bands {
		if offset >= p.Bands[i].StartsAt && offset < p.Bands[i].EndsAt {
			chosen = &p.Bands[i]
			break
		}
	}
	if chosen == nil {
		return Charge{}, errors.New("no pricing band covers time")
	}
	usage := units * chosen.RateFen * chosen.MultiplierPermille / 1000
	return Charge{PlanID: p.ID, Currency: p.Currency, PlanVersion: p.Version, Units: units, BaseFeeFen: p.BaseFeeFen, UsageFeeFen: usage, TotalFen: p.BaseFeeFen + usage, Band: chosen.Name, CalculatedAt: time.Now().UTC()}, nil
}
func (c *Catalog) Deactivate(id string, version int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.plans[id]
	if !ok {
		return errors.New("pricing plan missing")
	}
	if p.Version != version {
		return errors.New("pricing version conflict")
	}
	p.Active = false
	p.Version++
	c.plans[id] = p
	return nil
}

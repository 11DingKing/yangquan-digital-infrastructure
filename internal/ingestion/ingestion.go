package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/scenario"
)

type State string

const (
	Received    State = "received"
	Validated   State = "validated"
	Stored      State = "stored"
	Quarantined State = "quarantined"
	Duplicate   State = "duplicate"
)

type Observation struct {
	ID, AssetID, SourceID string
	Sequence              int64
	ObservedAt            time.Time
	Payload               []byte
	Checksum              string
}
type Receipt struct {
	ObservationID         string
	State                 State
	Message               string
	ReceivedAt, UpdatedAt time.Time
	Attempts              int
}
type BatchResult struct {
	Receipts                       []Receipt
	Accepted, Rejected, Duplicates int
}
type Store struct {
	mu           sync.Mutex
	observations map[string]Observation
	sequences    map[string]int64
	receipts     map[string]Receipt
	clock        func() time.Time
}

func New() *Store {
	return &Store{observations: make(map[string]Observation), sequences: make(map[string]int64), receipts: make(map[string]Receipt), clock: time.Now}
}
func (s *Store) Accept(ctx context.Context, o Observation) (Receipt, error) {
	if e := ctx.Err(); e != nil {
		return Receipt{}, e
	}
	if o.ID == "" || o.AssetID == "" || o.SourceID == "" || o.Sequence <= 0 || o.ObservedAt.IsZero() || len(o.Payload) == 0 {
		return Receipt{}, errors.New("observation fields required")
	}
	digest := sha256.Sum256(o.Payload)
	computed := hex.EncodeToString(digest[:])
	if o.Checksum != "" && o.Checksum != computed {
		return s.quarantine(o.ID, "checksum mismatch"), nil
	}
	o.Checksum = computed
	key := o.AssetID + ":" + o.SourceID
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.observations[o.ID]; ok {
		if old.Checksum == o.Checksum {
			return s.receiptLocked(o.ID, Duplicate, "same observation already stored"), nil
		}
		return s.receiptLocked(o.ID, Quarantined, "observation id reused with different payload"), nil
	}
	if o.Sequence <= s.sequences[key] {
		return s.receiptLocked(o.ID, Quarantined, fmt.Sprintf("sequence %d does not advance beyond %d", o.Sequence, s.sequences[key])), nil
	}
	now := s.clock().UTC()
	receipt := Receipt{ObservationID: o.ID, State: Stored, ReceivedAt: now, UpdatedAt: now, Attempts: 1}
	s.observations[o.ID] = cloneObservation(o)
	s.sequences[key] = o.Sequence
	s.receipts[o.ID] = receipt
	return receipt, nil
}

// AcceptSequenced joins the vehicle sequence watermark to the stored observation receipt.
func (s *Store) AcceptSequenced(ctx context.Context, stream *scenario.Stream, event scenario.Event, o Observation) (Receipt, error) {
	if err := stream.Accept(event); err != nil {
		return Receipt{}, err
	}
	receipt, err := s.Accept(ctx, o)
	if err != nil {
		return receipt, err
	}
	if receipt.State != Stored {
		return receipt, fmt.Errorf("observation not stored: %s", receipt.State)
	}
	return receipt, nil
}
func (s *Store) AcceptBatch(ctx context.Context, items []Observation) BatchResult {
	result := BatchResult{Receipts: make([]Receipt, 0, len(items))}
	for _, item := range items {
		receipt, e := s.Accept(ctx, item)
		if e != nil {
			receipt = Receipt{ObservationID: item.ID, State: Quarantined, Message: e.Error(), ReceivedAt: s.clock().UTC(), UpdatedAt: s.clock().UTC()}
		}
		result.Receipts = append(result.Receipts, receipt)
		switch receipt.State {
		case Stored:
			result.Accepted++
		case Duplicate:
			result.Duplicates++
		default:
			result.Rejected++
		}
	}
	return result
}
func (s *Store) Get(id string) (Observation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.observations[id]
	return cloneObservation(o), ok
}
func (s *Store) Receipt(id string) (Receipt, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.receipts[id]
	return r, ok
}
func (s *Store) ByAsset(asset string, from, to time.Time) []Observation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Observation{}
	for _, o := range s.observations {
		if o.AssetID == asset && !o.ObservedAt.Before(from) && o.ObservedAt.Before(to) {
			out = append(out, cloneObservation(o))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ObservedAt.Equal(out[j].ObservedAt) {
			return out[i].Sequence < out[j].Sequence
		}
		return out[i].ObservedAt.Before(out[j].ObservedAt)
	})
	return out
}
func (s *Store) DeleteBefore(before time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for id, o := range s.observations {
		if o.ObservedAt.Before(before) {
			delete(s.observations, id)
			delete(s.receipts, id)
			n++
		}
	}
	return n
}
func (s *Store) quarantine(id, message string) Receipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.receiptLocked(id, Quarantined, message)
}
func (s *Store) receiptLocked(id string, state State, message string) Receipt {
	now := s.clock().UTC()
	r, ok := s.receipts[id]
	if !ok {
		r = Receipt{ObservationID: id, ReceivedAt: now}
	}
	r.State = state
	r.Message = message
	r.UpdatedAt = now
	r.Attempts++
	s.receipts[id] = r
	return r
}
func cloneObservation(o Observation) Observation {
	o.Payload = append([]byte(nil), o.Payload...)
	return o
}

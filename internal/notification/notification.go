package notification

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/11DingKing/yangquan-digital-infrastructure/internal/dispatch"
)

type Channel string

const (
	Webhook Channel = "webhook"
	Email   Channel = "email"
	SMS     Channel = "sms"
)

type State string

const (
	Queued     State = "queued"
	Sending    State = "sending"
	Sent       State = "sent"
	Retry      State = "retry"
	Dead       State = "dead"
	Suppressed State = "suppressed"
)

type Message struct {
	ID, Recipient, Template, DedupKey, Payload string
	Channel                                    Channel
	State                                      State
	Attempts, MaxAttempts, Version             int
	AvailableAt, CreatedAt, UpdatedAt          time.Time
	LastError                                  string
}
type Queue struct {
	mu       sync.Mutex
	messages map[string]Message
	dedup    map[string]string
	clock    func() time.Time
}

func New() *Queue {
	return &Queue{messages: make(map[string]Message), dedup: make(map[string]string), clock: time.Now}
}
func (q *Queue) Enqueue(m Message) (Message, error) {
	if m.ID == "" || m.Recipient == "" || m.Template == "" || m.DedupKey == "" {
		return Message{}, errors.New("message fields required")
	}
	if m.Channel != Webhook && m.Channel != Email && m.Channel != SMS {
		return Message{}, errors.New("unsupported channel")
	}
	if m.MaxAttempts <= 0 {
		m.MaxAttempts = 5
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if existingID, ok := q.dedup[m.DedupKey]; ok {
		return q.messages[existingID], nil
	}
	if _, ok := q.messages[m.ID]; ok {
		return Message{}, errors.New("message exists")
	}
	now := q.clock().UTC()
	m.State = Queued
	m.Version = 1
	m.CreatedAt = now
	m.UpdatedAt = now
	m.AvailableAt = now
	q.messages[m.ID] = m
	q.dedup[m.DedupKey] = m.ID
	return m, nil
}
func (q *Queue) Claim(limit int, now time.Time) []Message {
	q.mu.Lock()
	defer q.mu.Unlock()
	eligible := []Message{}
	for _, m := range q.messages {
		if (m.State == Queued || m.State == Retry) && !m.AvailableAt.After(now) {
			eligible = append(eligible, m)
		}
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].AvailableAt.Before(eligible[j].AvailableAt) })
	if limit > 0 && len(eligible) > limit {
		eligible = eligible[:limit]
	}
	for i, m := range eligible {
		m.State = Sending
		m.Attempts++
		m.Version++
		m.UpdatedAt = now.UTC()
		q.messages[m.ID] = m
		eligible[i] = m
	}
	return eligible
}
func (q *Queue) Complete(id string, version int) error { return q.finish(id, version, nil, false) }
func (q *Queue) Fail(id string, version int, err error, retryAfter time.Duration) error {
	if err == nil {
		return errors.New("failure requires error")
	}
	return q.finish(id, version, err, retryAfter > 0)
}
func (q *Queue) finish(id string, version int, failure error, retryable bool) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.messages[id]
	if !ok {
		return errors.New("message missing")
	}
	if m.State != Sending || m.Version != version {
		return errors.New("message conflict")
	}
	now := q.clock().UTC()
	if failure == nil {
		m.State = Sent
		m.LastError = ""
	} else {
		m.LastError = failure.Error()
		if retryable && m.Attempts < m.MaxAttempts {
			m.State = Retry
			m.AvailableAt = now.Add(time.Duration(1<<min(m.Attempts, 8)) * time.Second)
		} else {
			m.State = Dead
		}
	}
	m.Version++
	m.UpdatedAt = now
	q.messages[id] = m
	return nil
}
func (q *Queue) Suppress(id, reason string, version int) error {
	if reason == "" {
		return errors.New("suppression reason required")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.messages[id]
	if !ok {
		return errors.New("message missing")
	}
	if m.Version != version || (m.State != Queued && m.State != Retry) {
		return errors.New("message conflict")
	}
	m.State = Suppressed
	m.LastError = reason
	m.Version++
	m.UpdatedAt = q.clock().UTC()
	q.messages[id] = m
	return nil
}
func (q *Queue) Get(id string) (Message, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.messages[id]
	return m, ok
}
func (q *Queue) Run(ctx context.Context, send func(context.Context, Message) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		claimed := q.Claim(10, q.clock())
		if len(claimed) == 0 {
			return nil
		}
		for _, m := range claimed {
			err := send(ctx, m)
			if err == nil {
				if e := q.Complete(m.ID, m.Version); e != nil {
					return e
				}
			} else if e := q.Fail(m.ID, m.Version, fmt.Errorf("send: %w", err), time.Second); e != nil {
				return e
			}
		}
	}
}

func (q *Queue) RunDispatched(ctx context.Context, d *dispatch.Dispatcher, send func(context.Context, Message) error) error {
	return q.Run(ctx, func(sendCtx context.Context, message Message) error {
		return d.SubmitAndWait(sendCtx, dispatch.Task{
			ID: message.ID,
			Run: func(context.Context) error {
				return send(sendCtx, message)
			},
		})
	})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

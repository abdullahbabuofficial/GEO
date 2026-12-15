package main

import (
	"context"
	"sync"
	"time"
)

// EventDeduper provides durable event-id idempotency for carrier webhooks.
type EventDeduper interface {
	// Exists reports whether eventID was already successfully processed.
	Exists(ctx context.Context, eventID string) (bool, error)
	// Mark records a successfully processed eventID.
	Mark(ctx context.Context, eventID string) error
}

// MemoryEventDeduper is an in-memory TTL map suitable for local/dev.
type MemoryEventDeduper struct {
	mu   sync.Mutex
	ttl  time.Duration
	seen map[string]time.Time
}

func NewMemoryEventDeduper(ttl time.Duration) *MemoryEventDeduper {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &MemoryEventDeduper{
		ttl:  ttl,
		seen: make(map[string]time.Time),
	}
}

func (d *MemoryEventDeduper) Exists(ctx context.Context, eventID string) (bool, error) {
	_ = ctx
	if eventID == "" {
		return false, nil
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gcLocked(now)
	exp, ok := d.seen[eventID]
	return ok && now.Before(exp), nil
}

func (d *MemoryEventDeduper) Mark(ctx context.Context, eventID string) error {
	_ = ctx
	if eventID == "" {
		return nil
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gcLocked(now)
	d.seen[eventID] = now.Add(d.ttl)
	return nil
}

// Seen is retained for older call sites/tests: check-or-mark in one step.
// Prefer Exists + Mark after successful ingest for webhook handlers.
func (d *MemoryEventDeduper) Seen(ctx context.Context, eventID string) (bool, error) {
	dup, err := d.Exists(ctx, eventID)
	if err != nil || dup {
		return dup, err
	}
	return false, d.Mark(ctx, eventID)
}

func (d *MemoryEventDeduper) gcLocked(now time.Time) {
	for id, exp := range d.seen {
		if now.After(exp) {
			delete(d.seen, id)
		}
	}
}

// PostgresEventDeduper is a scaffold for durable deduplication against Postgres.
type PostgresEventDeduper struct {
	TryInsert func(ctx context.Context, eventID string) (inserted bool, err error)
}

func (d *PostgresEventDeduper) Exists(ctx context.Context, eventID string) (bool, error) {
	// Without a dedicated lookup, treat as unknown (not duplicate).
	// Callers should Mark via TryInsert after successful ingest.
	_ = ctx
	_ = eventID
	return false, nil
}

func (d *PostgresEventDeduper) Mark(ctx context.Context, eventID string) error {
	if d.TryInsert == nil {
		return nil
	}
	_, err := d.TryInsert(ctx, eventID)
	return err
}

func (d *PostgresEventDeduper) Seen(ctx context.Context, eventID string) (bool, error) {
	if d.TryInsert == nil {
		return false, nil
	}
	inserted, err := d.TryInsert(ctx, eventID)
	if err != nil {
		return false, err
	}
	return !inserted, nil
}

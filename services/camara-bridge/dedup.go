package main

import (
	"context"
	"sync"
	"time"
)

// EventDeduper provides durable event-id idempotency for carrier webhooks.
// MemoryEventDeduper is the default; PostgresEventDeduper is the durable interface
// target for production (implementation scaffold only until Lead wires DB).
type EventDeduper interface {
	// Seen reports whether eventID was already processed. If not, it records it.
	// Returns (duplicate, error).
	Seen(ctx context.Context, eventID string) (bool, error)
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

func (d *MemoryEventDeduper) Seen(ctx context.Context, eventID string) (bool, error) {
	_ = ctx
	if eventID == "" {
		return false, nil
	}
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gcLocked(now)
	if exp, ok := d.seen[eventID]; ok && now.Before(exp) {
		return true, nil
	}
	d.seen[eventID] = now.Add(d.ttl)
	return false, nil
}

func (d *MemoryEventDeduper) gcLocked(now time.Time) {
	for id, exp := range d.seen {
		if now.After(exp) {
			delete(d.seen, id)
		}
	}
}

// PostgresEventDeduper is a scaffold for durable deduplication against Postgres.
// Wire with pgx once database/migrations land an events_seen table (Lead-owned).
type PostgresEventDeduper struct {
	// Exec is expected to run something like:
	//   INSERT INTO camara_event_dedup (event_id, seen_at) VALUES ($1, now())
	//   ON CONFLICT (event_id) DO NOTHING RETURNING event_id
	// Returning empty means duplicate.
	TryInsert func(ctx context.Context, eventID string) (inserted bool, err error)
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

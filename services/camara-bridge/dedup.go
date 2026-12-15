package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EventDeduper provides atomic, durable event-id idempotency for carrier webhooks.
type EventDeduper interface {
	// TryClaim atomically claims (provider, eventID). It returns claimed=true
	// only for the first caller; concurrent or repeated callers receive claimed=false.
	TryClaim(ctx context.Context, provider, eventID, ownerID string, payloadHash []byte) (claimed bool, err error)
	// Release deletes a claim if downstream processing fails transiently so carrier retries are not silently dropped.
	Release(ctx context.Context, provider, eventID string) error
}

// MemoryEventDeduper is an in-memory TTL map suitable for local/dev and unit tests.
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

// TryClaim atomically checks and inserts (provider, eventID) under a single mutex.
func (d *MemoryEventDeduper) TryClaim(ctx context.Context, provider, eventID, ownerID string, payloadHash []byte) (bool, error) {
	_ = ctx
	_ = ownerID
	_ = payloadHash
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return false, nil
	}
	provider = normalizeProvider(provider)
	key := provider + "\x00" + eventID

	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gcLocked(now)
	if exp, ok := d.seen[key]; ok && now.Before(exp) {
		return false, nil
	}
	d.seen[key] = now.Add(d.ttl)
	return true, nil
}

// Release removes (provider, eventID) so a transient failure can be retried by the carrier.
func (d *MemoryEventDeduper) Release(ctx context.Context, provider, eventID string) error {
	_ = ctx
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return nil
	}
	provider = normalizeProvider(provider)
	key := provider + "\x00" + eventID
	d.mu.Lock()
	delete(d.seen, key)
	d.mu.Unlock()
	return nil
}

func (d *MemoryEventDeduper) gcLocked(now time.Time) {
	for id, exp := range d.seen {
		if now.After(exp) {
			delete(d.seen, id)
		}
	}
}

// PostgresEventDeduper enforces atomic deduplication against Postgres.
// It uses the RLS-safe SECURITY DEFINER function camara_try_claim_event()
// (for non-superuser geo_app) and falls back to INSERT ... ON CONFLICT DO NOTHING
// RETURNING event_id if the helper function is not installed.
type PostgresEventDeduper struct {
	pool *pgxpool.Pool
}

func NewPostgresEventDeduper(pool *pgxpool.Pool) *PostgresEventDeduper {
	return &PostgresEventDeduper{pool: pool}
}

func (d *PostgresEventDeduper) TryClaim(ctx context.Context, provider, eventID, ownerID string, payloadHash []byte) (bool, error) {
	if d == nil || d.pool == nil {
		return false, errors.New("postgres deduper pool is nil")
	}
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return false, nil
	}
	provider = normalizeProvider(provider)
	ownerParam := nullableUUID(ownerID)

	var claimed bool
	err := d.pool.QueryRow(ctx,
		`SELECT camara_try_claim_event($1, $2, $3, $4)`,
		provider, eventID, ownerParam, payloadHash,
	).Scan(&claimed)
	if err == nil {
		return claimed, nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42883" {
		var insertedID string
		err2 := d.pool.QueryRow(ctx,
			`INSERT INTO camara_events_dedup (provider, event_id, owner_id, payload_hash)
			 VALUES ($1, $2, $3, $4)
			 ON CONFLICT (provider, event_id) DO NOTHING
			 RETURNING event_id`,
			provider, eventID, ownerParam, payloadHash,
		).Scan(&insertedID)
		if errors.Is(err2, pgx.ErrNoRows) {
			return false, nil
		}
		if err2 != nil {
			return false, err2
		}
		return true, nil
	}

	return false, err
}

// Release removes a failed transient claim from camara_events_dedup so carrier retries succeed.
func (d *PostgresEventDeduper) Release(ctx context.Context, provider, eventID string) error {
	if d == nil || d.pool == nil {
		return nil
	}
	eventID = strings.TrimSpace(eventID)
	if eventID == "" {
		return nil
	}
	provider = normalizeProvider(provider)
	_, err := d.pool.Exec(ctx, `SELECT camara_release_event($1, $2)`, provider, eventID)
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42883" {
		_, err2 := d.pool.Exec(ctx,
			`DELETE FROM camara_events_dedup WHERE provider = $1 AND event_id = $2`,
			provider, eventID,
		)
		return err2
	}
	return err
}

func normalizeProvider(provider string) string {
	p := strings.TrimSpace(strings.ToLower(provider))
	if p == "" {
		return ModeSimulator
	}
	return p
}

func nullableUUID(raw string) any {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil
	}
	return id
}

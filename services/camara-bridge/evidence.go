package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NetworkEvidence is carrier-derived confidence input forwarded to the
// ConfidenceEvidence sink. Callers must not log raw coordinates or MSISDN.
type NetworkEvidence struct {
	EventID      string
	Provider     string // simulator | provider
	OwnerID      string // optional UUID string
	EvidenceType string // location_verification | geofence_enter | geofence_exit | sim_swap | camara_event
	Mode         string // simulated | provider (maps from simulator/provider)
	DeviceRef    string // opaque reference — never log as phone
	Subscription string
	ObservedAt   time.Time
	Accepted     bool
	RejectReason string
	Attributes   map[string]string // non-PII attributes only (e.g. verificationResult)
}

// ConfidenceEvidenceSink receives accepted network evidence for the confidence
// engine and records rejected webhook outcomes separately.
type ConfidenceEvidenceSink interface {
	IngestNetworkEvidence(ctx context.Context, ev NetworkEvidence) error
	RecordRejectedEvidence(ctx context.Context, ev NetworkEvidence, reason string) error
}

// MemoryEvidenceStore is an in-memory sink used for local/dev and unit tests
// when DATABASE_URL is unset.
type MemoryEvidenceStore struct {
	log      *slog.Logger
	mu       sync.Mutex
	all      []NetworkEvidence
	rejected []NetworkEvidence
}

// MemoryEvidenceSink is retained as an alias for MemoryEvidenceStore.
type MemoryEvidenceSink = MemoryEvidenceStore

func NewMemoryEvidenceStore(log *slog.Logger) *MemoryEvidenceStore {
	if log == nil {
		log = slog.Default()
	}
	return &MemoryEvidenceStore{log: log}
}

func NewMemoryEvidenceSink(log *slog.Logger) *MemoryEvidenceStore {
	return NewMemoryEvidenceStore(log)
}

func (s *MemoryEvidenceStore) IngestNetworkEvidence(ctx context.Context, ev NetworkEvidence) error {
	_ = ctx
	ev.Accepted = true
	ev.RejectReason = ""

	s.mu.Lock()
	s.all = append(s.all, ev)
	if len(s.all) > 1000 {
		s.all = s.all[len(s.all)-1000:]
	}
	n := len(s.all)
	s.mu.Unlock()

	s.log.Info("network evidence ingested",
		"event_id", ev.EventID,
		"evidence_type", ev.EvidenceType,
		"mode", ev.Mode,
		"buffered", n,
	)
	return nil
}

func (s *MemoryEvidenceStore) RecordRejectedEvidence(ctx context.Context, ev NetworkEvidence, reason string) error {
	_ = ctx
	ev.Accepted = false
	ev.RejectReason = reason

	s.mu.Lock()
	s.rejected = append(s.rejected, ev)
	if len(s.rejected) > 1000 {
		s.rejected = s.rejected[len(s.rejected)-1000:]
	}
	s.mu.Unlock()

	s.log.Info("network evidence rejected",
		"event_id", ev.EventID,
		"evidence_type", ev.EvidenceType,
		"mode", ev.Mode,
		"reason", reason,
	)
	return nil
}

// Snapshot returns accepted evidence available to the confidence engine.
func (s *MemoryEvidenceStore) Snapshot() []NetworkEvidence {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]NetworkEvidence, len(s.all))
	copy(out, s.all)
	return out
}

// RejectedSnapshot returns rejected webhook records (e.g., consent_denied).
func (s *MemoryEvidenceStore) RejectedSnapshot() []NetworkEvidence {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]NetworkEvidence, len(s.rejected))
	copy(out, s.rejected)
	return out
}

// PostgresEvidenceStore persists verified and rejected CAMARA webhook evidence
// into the camara_evidence table with ON CONFLICT (provider, event_id) DO NOTHING.
type PostgresEvidenceStore struct {
	pool *pgxpool.Pool
	log  *slog.Logger
}

func NewPostgresEvidenceStore(pool *pgxpool.Pool, log *slog.Logger) *PostgresEvidenceStore {
	if log == nil {
		log = slog.Default()
	}
	return &PostgresEvidenceStore{pool: pool, log: log}
}

func (s *PostgresEvidenceStore) IngestNetworkEvidence(ctx context.Context, ev NetworkEvidence) error {
	ev.Accepted = true
	ev.RejectReason = ""
	if err := s.insert(ctx, ev); err != nil {
		return err
	}
	s.log.Info("network evidence persisted",
		"event_id", ev.EventID,
		"evidence_type", ev.EvidenceType,
		"mode", ev.Mode,
		"accepted", true,
	)
	return nil
}

func (s *PostgresEvidenceStore) RecordRejectedEvidence(ctx context.Context, ev NetworkEvidence, reason string) error {
	ev.Accepted = false
	ev.RejectReason = reason
	if err := s.insert(ctx, ev); err != nil {
		return err
	}
	s.log.Info("network evidence rejected and persisted",
		"event_id", ev.EventID,
		"evidence_type", ev.EvidenceType,
		"mode", ev.Mode,
		"accepted", false,
		"reason", reason,
	)
	return nil
}

func (s *PostgresEvidenceStore) insert(ctx context.Context, ev NetworkEvidence) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres evidence store pool is nil")
	}

	ownerID, hasOwner, err := resolveOwnerUUID(ctx, s.pool, ev.OwnerID)
	if err != nil {
		return err
	}

	provider := normalizeProvider(ev.Provider)
	deviceRef := strings.TrimSpace(ev.DeviceRef)
	if deviceRef == "" {
		deviceRef = "unknown"
	}
	observed := ev.ObservedAt
	if observed.IsZero() {
		observed = time.Now().UTC()
	}
	simulated := ev.Mode != "provider"

	payloadMap := map[string]any{
		"mode":            ev.Mode,
		"subscription_id": ev.Subscription,
		"attributes":      ev.Attributes,
	}
	payloadJSON, err := json.Marshal(payloadMap)
	if err != nil {
		return err
	}

	var reason any
	if strings.TrimSpace(ev.RejectReason) != "" {
		reason = strings.TrimSpace(ev.RejectReason)
	}

	var ownerParam any
	if hasOwner {
		ownerParam = ownerID
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if hasOwner {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID.String()); err != nil {
			return err
		}
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO camara_evidence (
			owner_id, device_id, event_id, provider, event_type,
			simulated, accepted, reason, payload, observed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (provider, event_id) DO NOTHING`,
		ownerParam,
		deviceRef,
		ev.EventID,
		provider,
		ev.EvidenceType,
		simulated,
		ev.Accepted,
		reason,
		payloadJSON,
		observed,
	)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// NewPostgresConsentChecker returns a ConsentChecker backed by the RLS-safe
// camara_is_enrichment_granted(UUID) SQL helper. When ownerID is omitted from
// the carrier payload, it resolves the single owner via auth_get_setup_state().
func NewPostgresConsentChecker(pool *pgxpool.Pool) func(ctx context.Context, ownerID string) (bool, error) {
	return func(ctx context.Context, ownerID string) (bool, error) {
		if pool == nil {
			return false, errors.New("postgres consent checker pool is nil")
		}
		resolvedOwner, ok, err := resolveOwnerUUID(ctx, pool, ownerID)
		if err != nil {
			return false, err
		}
		if !ok {
			// Single owner has not bootstrapped yet — fail closed.
			return false, nil
		}

		var granted bool
		err = pool.QueryRow(ctx, `SELECT camara_is_enrichment_granted($1)`, resolvedOwner).Scan(&granted)
		if err == nil {
			return granted, nil
		}

		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42883" {
			err2 := pool.QueryRow(ctx,
				`SELECT EXISTS (
					SELECT 1 FROM consents
					WHERE owner_id = $1
					  AND scope = 'camara_enrichment'
					  AND device_id IS NULL
					  AND granted = TRUE
					  AND revoked_at IS NULL
				)`,
				resolvedOwner,
			).Scan(&granted)
			return granted, err2
		}
		return false, err
	}
}

func resolveOwnerUUID(ctx context.Context, pool *pgxpool.Pool, ownerID string) (uuid.UUID, bool, error) {
	raw := strings.TrimSpace(ownerID)
	if raw != "" {
		id, err := uuid.Parse(raw)
		if err == nil {
			return id, true, nil
		}
	}
	if pool == nil {
		return uuid.Nil, false, nil
	}

	var id uuid.UUID
	err := pool.QueryRow(ctx, `SELECT owner_id FROM auth_get_setup_state() LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, true, nil
}

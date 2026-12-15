package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const recordingKeyPrefix = "recording:device:"

// TripPoint is a durable recorded sample. Live-only points must never use this path.
type TripPoint struct {
	OwnerID        string    `json:"owner_id,omitempty"`
	DeviceID       string    `json:"device_id"`
	TripID         string    `json:"trip_id"`
	Lat            float64   `json:"lat"`
	Lon            float64   `json:"lon"`
	AccuracyM      *float64  `json:"accuracy_m,omitempty"`
	SpeedMPS       *float64  `json:"speed_mps,omitempty"`
	HeadingDeg     *float64  `json:"heading_deg,omitempty"`
	AltitudeM      *float64  `json:"altitude_m,omitempty"`
	Confidence     *float32  `json:"confidence,omitempty"`
	Source         string    `json:"source,omitempty"`
	Seq            *int64    `json:"seq,omitempty"`
	IdempotencyKey string    `json:"idempotency_key,omitempty"`
	ObservedAt     time.Time `json:"observed_at"`
	ReceivedAt     time.Time `json:"received_at"`
}

// TripStore is the durable persistence interface for recorded trips.
// Production writes to Postgres/Timescale via PostgresTripStore; unit tests without DB use MemoryTripStore.
type TripStore interface {
	AppendPoint(ctx context.Context, point TripPoint) error
	Points(tripID string) []TripPoint
}

// ActiveTripChecker verifies whether an explicit trip_id is currently recording in Postgres.
type ActiveTripChecker interface {
	IsTripRecording(ctx context.Context, ownerID, deviceID, tripID string) (bool, error)
}

// selectTripStore chooses PostgresTripStore whenever DATABASE_URL is configured (or pool != nil).
// Refuses to fall back to MemoryTripStore when DATABASE_URL is set.
func selectTripStore(databaseURL string, pool *pgxpool.Pool) (TripStore, error) {
	if strings.TrimSpace(databaseURL) != "" {
		if pool == nil {
			return nil, errors.New("DATABASE_URL is set but database pool is nil; refusing in-memory trip store fallback")
		}
		return NewPostgresTripStore(pool), nil
	}
	if pool != nil {
		return NewPostgresTripStore(pool), nil
	}
	return NewMemoryTripStore(), nil
}

// PostgresTripStore durably persists recorded trip points into Postgres/Timescale
// using RLS owner scoping (`app.current_owner_id`) and idempotent conflict handling.
type PostgresTripStore struct {
	pool *pgxpool.Pool
}

// NewPostgresTripStore constructs a Postgres-backed TripStore.
func NewPostgresTripStore(pool *pgxpool.Pool) *PostgresTripStore {
	return &PostgresTripStore{pool: pool}
}

// AppendPoint writes one recorded point inside an RLS-scoped transaction,
// ignores duplicates on (trip_id, seq), (trip_id, idempotency_key), or (trip_id, recorded_at),
// increments trips.point_count only when a row was inserted, and commits before returning.
func (s *PostgresTripStore) AppendPoint(ctx context.Context, point TripPoint) error {
	if s == nil || s.pool == nil {
		return errors.New("postgres trip store unavailable")
	}
	if strings.TrimSpace(point.OwnerID) == "" {
		return errors.New("trip point missing owner_id")
	}
	if strings.TrimSpace(point.TripID) == "" {
		return errors.New("trip point missing trip_id")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, point.OwnerID); err != nil {
		return err
	}

	source := strings.TrimSpace(point.Source)
	if source == "" {
		source = "device"
	}
	var idemKey *string
	if k := strings.TrimSpace(point.IdempotencyKey); k != "" {
		idemKey = &k
	}
	recordedAt := point.ObservedAt
	if recordedAt.IsZero() {
		recordedAt = time.Now().UTC()
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO trip_points (
			trip_id, owner_id, recorded_at, location,
			accuracy_m, speed_mps, heading_deg, altitude_m,
			confidence, source, seq, idempotency_key
		) VALUES (
			$1, $2, $3, ST_SetSRID(ST_MakePoint($4, $5), 4326)::geography,
			$6, $7, $8, $9,
			$10, $11, $12, $13
		)
		ON CONFLICT DO NOTHING
	`,
		point.TripID,
		point.OwnerID,
		recordedAt.UTC(),
		point.Lon, // ST_MakePoint(lon, lat)
		point.Lat,
		point.AccuracyM,
		point.SpeedMPS,
		point.HeadingDeg,
		point.AltitudeM,
		point.Confidence,
		source,
		point.Seq,
		idemKey,
	)
	if err != nil {
		return err
	}

	if tag.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE trips
			SET point_count = point_count + 1
			WHERE id = $1 AND owner_id = $2
		`, point.TripID, point.OwnerID); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// IsTripRecording reports whether tripID exists for (ownerID, deviceID) with status = 'recording'.
func (s *PostgresTripStore) IsTripRecording(ctx context.Context, ownerID, deviceID, tripID string) (bool, error) {
	if s == nil || s.pool == nil {
		return false, errors.New("postgres trip store unavailable")
	}
	if strings.TrimSpace(ownerID) == "" || strings.TrimSpace(tripID) == "" {
		return false, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return false, err
	}
	var active bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM trips
			WHERE id = $1
			  AND owner_id = $2
			  AND device_id = $3
			  AND status = 'recording'
			  AND COALESCE((metadata->>'paused')::boolean, false) = false
		)
	`, tripID, ownerID, deviceID).Scan(&active)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return active, nil
}

// Points satisfies TripStore; durable point reads in production are served by core-api.
func (s *PostgresTripStore) Points(_ string) []TripPoint {
	return nil
}

// MemoryTripStore is an in-memory TripStore for unit tests without Postgres.
// Enforces idempotency on (trip_id, seq) and (trip_id, idempotency_key).
type MemoryTripStore struct {
	mu       sync.Mutex
	data     map[string][]TripPoint
	seenSeq  map[string]map[int64]struct{}
	seenIdem map[string]map[string]struct{}
}

// NewMemoryTripStore constructs an empty in-memory trip store.
func NewMemoryTripStore() *MemoryTripStore {
	return &MemoryTripStore{
		data:     make(map[string][]TripPoint),
		seenSeq:  make(map[string]map[int64]struct{}),
		seenIdem: make(map[string]map[string]struct{}),
	}
}

func (s *MemoryTripStore) AppendPoint(_ context.Context, point TripPoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if point.Seq != nil {
		if s.seenSeq[point.TripID] == nil {
			s.seenSeq[point.TripID] = make(map[int64]struct{})
		}
		if _, dup := s.seenSeq[point.TripID][*point.Seq]; dup {
			return nil
		}
	}
	if k := strings.TrimSpace(point.IdempotencyKey); k != "" {
		if s.seenIdem[point.TripID] == nil {
			s.seenIdem[point.TripID] = make(map[string]struct{})
		}
		if _, dup := s.seenIdem[point.TripID][k]; dup {
			return nil
		}
		s.seenIdem[point.TripID][k] = struct{}{}
	}
	if point.Seq != nil {
		s.seenSeq[point.TripID][*point.Seq] = struct{}{}
	}

	s.data[point.TripID] = append(s.data[point.TripID], point)
	return nil
}

func (s *MemoryTripStore) Points(tripID string) []TripPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.data[tripID]
	out := make([]TripPoint, len(src))
	copy(out, src)
	return out
}

// RecordingRegistry tracks which devices currently have trip recording active.
// Supports in-memory state (unit tests / local control) and Redis `recording:device:{device_id}`.
type RecordingRegistry struct {
	mu    sync.RWMutex
	trips map[string]string // deviceID -> tripID
	redis *redis.Client
}

// NewRecordingRegistry returns an empty in-memory registry.
func NewRecordingRegistry() *RecordingRegistry {
	return &RecordingRegistry{trips: make(map[string]string)}
}

// NewRedisRecordingRegistry creates a registry that also reads/writes Redis `recording:device:{device_id}`.
func NewRedisRecordingRegistry(rdb *redis.Client) *RecordingRegistry {
	return &RecordingRegistry{
		trips: make(map[string]string),
		redis: rdb,
	}
}

// Start marks deviceID as recording under tripID.
func (r *RecordingRegistry) Start(deviceID, tripID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.trips[deviceID] = tripID
	r.mu.Unlock()
}

// StartWithContext marks deviceID as recording in memory and (if configured) in Redis.
func (r *RecordingRegistry) StartWithContext(ctx context.Context, deviceID, tripID string) {
	r.Start(deviceID, tripID)
	if r != nil && r.redis != nil {
		_ = r.redis.Set(ctx, recordingKeyPrefix+deviceID, tripID, 24*time.Hour).Err()
	}
}

// Stop clears recording for deviceID.
func (r *RecordingRegistry) Stop(deviceID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	delete(r.trips, deviceID)
	r.mu.Unlock()
}

// StopWithContext clears recording in memory and (if configured) in Redis.
func (r *RecordingRegistry) StopWithContext(ctx context.Context, deviceID string) {
	r.Stop(deviceID)
	if r != nil && r.redis != nil {
		_ = r.redis.Del(ctx, recordingKeyPrefix+deviceID).Err()
	}
}

// ActiveTrip returns the trip id when recording is active in memory.
func (r *RecordingRegistry) ActiveTrip(deviceID string) (string, bool) {
	if r == nil {
		return "", false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.trips[deviceID]
	return id, ok
}

// ActiveTripContext checks Redis key `recording:device:{device_id}` first when Redis is configured,
// falling back to the in-memory registry.
func (r *RecordingRegistry) ActiveTripContext(ctx context.Context, deviceID string) (string, bool) {
	if r == nil {
		return "", false
	}
	if r.redis != nil {
		raw, err := r.redis.Get(ctx, recordingKeyPrefix+deviceID).Result()
		if err == nil {
			if tripID := parseRecordingRedisValue(raw); tripID != "" {
				return tripID, true
			}
		}
	}
	return r.ActiveTrip(deviceID)
}

func parseRecordingRedisValue(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "{") {
		var obj struct {
			TripID string `json:"trip_id"`
		}
		if err := json.Unmarshal([]byte(raw), &obj); err == nil {
			return strings.TrimSpace(obj.TripID)
		}
	}
	return raw
}

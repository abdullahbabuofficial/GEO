package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	defaultTripRetentionDays = int(privacy.TripPointMinRetention / (24 * time.Hour))
	defaultTripPointsLimit   = 1000
	maxTripPointsLimit       = 5000
)

// ListTrips returns owner trips (OpenAPI: { "trips": [...] }).
func (a *API) ListTrips(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	deviceID := strings.TrimSpace(r.URL.Query().Get("device_id"))
	if a.DB != nil {
		list, err := a.listTripsDB(r.Context(), sess.OwnerID, deviceID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"trips": list})
		return
	}
	list := a.resources().ListTrips(sess.OwnerID, deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"trips": list})
}

// CreateTrip creates trip metadata (usually via sessions/start) after verifying trip_recording consent.
func (a *API) CreateTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		DeviceID string `json:"device_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "device_id required")
		return
	}
	body.DeviceID = strings.TrimSpace(body.DeviceID)
	if body.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "device_id required"},
		})
		return
	}
	if a.Store != nil {
		recGranted, err := a.Store.IsConsentGranted(r.Context(), sess.OwnerID, "trip_recording")
		if err != nil {
			writeError(w, err)
			return
		}
		if !recGranted {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"error": map[string]any{"code": "consent_denied", "message": "trip_recording consent required"},
			})
			return
		}
	}
	if _, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, body.DeviceID); err != nil {
		writeError(w, err)
		return
	}
	now := time.Now().UTC()
	t := Trip{
		ID:             uuid.NewString(),
		OwnerID:        sess.OwnerID,
		DeviceID:       body.DeviceID,
		Status:         "recording",
		StartedAt:      now,
		PointCount:     0,
		RetentionUntil: now.AddDate(0, 0, defaultTripRetentionDays),
		CreatedAt:      now,
	}
	if a.DB != nil {
		if err := a.createTripDB(r.Context(), t.ID, t.OwnerID, t.DeviceID, t.StartedAt); err != nil {
			writeError(w, err)
			return
		}
	} else {
		a.resources().PutTrip(t)
	}
	writeJSON(w, http.StatusCreated, t)
}

// GetTrip returns one trip.
func (a *API) GetTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	var (
		t  Trip
		ok bool
	)
	if a.DB != nil {
		t, ok, err = a.getTripDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeError(w, err)
			return
		}
	} else {
		t, ok = a.resources().GetTrip(sess.OwnerID, id)
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// UpdateTrip patches trip status (recording, paused, stopped).
func (a *API) UpdateTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	switch body.Status {
	case "recording", "paused", "stopped", "":
		// valid
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid status"},
		})
		return
	}

	if a.DB != nil {
		t, ok, err := a.updateTripDB(r.Context(), sess.OwnerID, id, body.Status, time.Now().UTC())
		if err != nil {
			writeError(w, err)
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "trip not found"},
			})
			return
		}
		writeJSON(w, http.StatusOK, t)
		return
	}

	t, ok := a.resources().GetTrip(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	if body.Status != "" {
		t.Status = body.Status
		if body.Status == "stopped" && t.EndedAt == nil {
			now := time.Now().UTC()
			t.EndedAt = &now
		}
	}
	a.resources().PutTrip(t)
	writeJSON(w, http.StatusOK, t)
}

// DeleteTrip removes a trip and its cascaded trip_points.
func (a *API) DeleteTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if a.DB != nil {
		deleted, err := a.deleteTripDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeError(w, err)
			return
		}
		if !deleted {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "trip not found"},
			})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !a.resources().DeleteTrip(sess.OwnerID, id) {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TripPoints returns durable recorded points for a trip with Cache-Control: no-store.
func (a *API) TripPoints(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	id := chi.URLParam(r, "id")
	limit := parseClampedLimit(r.URL.Query().Get("limit"), defaultTripPointsLimit, maxTripPointsLimit)

	if a.DB != nil {
		points, ok, err := a.listTripPointsDB(r.Context(), sess.OwnerID, id, limit)
		if err != nil {
			writeError(w, err)
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "trip not found"},
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"trip_id": id,
			"points":  points,
		})
		return
	}

	if _, ok := a.resources().GetTrip(sess.OwnerID, id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"trip_id": id,
		"points":  []TripPoint{},
	})
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTripRow(s rowScanner) (Trip, error) {
	var (
		t         Trip
		sqlStatus string
		metaRaw   []byte
	)
	if err := s.Scan(
		&t.ID,
		&t.OwnerID,
		&t.DeviceID,
		&sqlStatus,
		&t.StartedAt,
		&t.EndedAt,
		&t.PointCount,
		&metaRaw,
		&t.CreatedAt,
	); err != nil {
		return Trip{}, err
	}
	var meta struct {
		Paused    bool     `json:"paused"`
		DistanceM *float64 `json:"distance_m"`
	}
	if len(metaRaw) > 0 {
		_ = json.Unmarshal(metaRaw, &meta)
	}
	t.Status = mapSQLTripStatus(sqlStatus, meta.Paused)
	t.DistanceM = meta.DistanceM
	t.StartedAt = t.StartedAt.UTC()
	if t.EndedAt != nil {
		u := t.EndedAt.UTC()
		t.EndedAt = &u
	}
	t.CreatedAt = t.CreatedAt.UTC()
	t.RetentionUntil = t.StartedAt.AddDate(0, 0, defaultTripRetentionDays)
	return t, nil
}

func mapSQLTripStatus(sqlStatus string, paused bool) string {
	switch sqlStatus {
	case "completed", "cancelled":
		return "stopped"
	case "recording":
		if paused {
			return "paused"
		}
		return "recording"
	default:
		if paused {
			return "paused"
		}
		return "stopped"
	}
}

func (a *API) listTripsDB(ctx context.Context, ownerID, deviceID string) ([]Trip, error) {
	if deviceID != "" {
		if _, err := uuid.Parse(deviceID); err != nil {
			return []Trip{}, nil
		}
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}

	var rows pgx.Rows
	if deviceID != "" {
		rows, err = tx.Query(ctx, `
			SELECT id::text, owner_id::text, device_id::text, status::text,
			       started_at, ended_at, point_count, metadata, created_at
			FROM trips
			WHERE owner_id = $1::uuid AND device_id = $2::uuid
			ORDER BY started_at DESC
		`, ownerID, deviceID)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT id::text, owner_id::text, device_id::text, status::text,
			       started_at, ended_at, point_count, metadata, created_at
			FROM trips
			WHERE owner_id = $1::uuid
			ORDER BY started_at DESC
		`, ownerID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Trip, 0)
	for rows.Next() {
		t, err := scanTripRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *API) getTripDB(ctx context.Context, ownerID, id string) (Trip, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Trip{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Trip{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Trip{}, false, err
	}
	row := tx.QueryRow(ctx, `
		SELECT id::text, owner_id::text, device_id::text, status::text,
		       started_at, ended_at, point_count, metadata, created_at
		FROM trips
		WHERE id = $1::uuid AND owner_id = $2::uuid
	`, id, ownerID)
	t, err := scanTripRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Trip{}, false, nil
		}
		return Trip{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Trip{}, false, err
	}
	return t, true, nil
}

func (a *API) updateTripDB(ctx context.Context, ownerID, id, status string, now time.Time) (Trip, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Trip{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Trip{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Trip{}, false, err
	}

	var row pgx.Row
	switch status {
	case "paused":
		row = tx.QueryRow(ctx, `
			UPDATE trips
			SET status = 'recording'::trip_status,
			    metadata = jsonb_set(COALESCE(metadata, '{}'::jsonb), '{paused}', 'true'::jsonb, true)
			WHERE id = $1::uuid AND owner_id = $2::uuid
			RETURNING id::text, owner_id::text, device_id::text, status::text,
			          started_at, ended_at, point_count, metadata, created_at
		`, id, ownerID)
	case "recording":
		row = tx.QueryRow(ctx, `
			UPDATE trips
			SET status = 'recording'::trip_status,
			    metadata = COALESCE(metadata, '{}'::jsonb) - 'paused'
			WHERE id = $1::uuid AND owner_id = $2::uuid
			RETURNING id::text, owner_id::text, device_id::text, status::text,
			          started_at, ended_at, point_count, metadata, created_at
		`, id, ownerID)
	case "stopped":
		row = tx.QueryRow(ctx, `
			UPDATE trips
			SET status = 'completed'::trip_status,
			    ended_at = COALESCE(ended_at, $3),
			    metadata = COALESCE(metadata, '{}'::jsonb) - 'paused'
			WHERE id = $1::uuid AND owner_id = $2::uuid
			RETURNING id::text, owner_id::text, device_id::text, status::text,
			          started_at, ended_at, point_count, metadata, created_at
		`, id, ownerID, now)
	default:
		row = tx.QueryRow(ctx, `
			SELECT id::text, owner_id::text, device_id::text, status::text,
			       started_at, ended_at, point_count, metadata, created_at
			FROM trips
			WHERE id = $1::uuid AND owner_id = $2::uuid
		`, id, ownerID)
	}

	t, err := scanTripRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Trip{}, false, nil
		}
		return Trip{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Trip{}, false, err
	}
	return t, true, nil
}

func (a *API) deleteTripDB(ctx context.Context, ownerID, id string) (bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM trips WHERE id = $1::uuid AND owner_id = $2::uuid`, id, ownerID)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (a *API) listTripPointsDB(ctx context.Context, ownerID, tripID string, limit int) ([]TripPoint, bool, error) {
	if _, err := uuid.Parse(tripID); err != nil {
		return nil, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, false, err
	}

	var deviceID string
	err = tx.QueryRow(ctx, `
		SELECT device_id::text
		FROM trips
		WHERE id = $1::uuid AND owner_id = $2::uuid
	`, tripID, ownerID).Scan(&deviceID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, err
	}

	rows, err := tx.Query(ctx, `
		SELECT ST_Y(location::geometry) AS latitude,
		       ST_X(location::geometry) AS longitude,
		       accuracy_m, speed_mps, heading_deg, altitude_m,
		       confidence, source, seq, recorded_at
		FROM trip_points
		WHERE trip_id = $1::uuid AND owner_id = $2::uuid
		ORDER BY recorded_at ASC, seq ASC
		LIMIT $3
	`, tripID, ownerID, limit)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	points := make([]TripPoint, 0)
	for rows.Next() {
		var (
			pt         TripPoint
			recordedAt time.Time
		)
		if err := rows.Scan(
			&pt.Latitude,
			&pt.Longitude,
			&pt.AccuracyM,
			&pt.SpeedMPS,
			&pt.HeadingDeg,
			&pt.AltitudeM,
			&pt.Confidence,
			&pt.Source,
			&pt.Seq,
			&recordedAt,
		); err != nil {
			return nil, false, err
		}
		recUTC := recordedAt.UTC()
		pt.Time = recUTC
		pt.TripID = tripID
		pt.DeviceID = deviceID
		pt.RecordedAt = recUTC
		pt.ReceivedAt = recUTC
		points = append(points, pt)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return points, true, nil
}

func parseClampedLimit(raw string, def, max int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

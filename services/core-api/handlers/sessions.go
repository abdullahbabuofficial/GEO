package handlers

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const recordingKeyTTL = 24 * time.Hour

// TrackingSession represents an active live/trip session for an owned device.
type TrackingSession struct {
	DeviceID  string    `json:"device_id"`
	OwnerID   string    `json:"owner_id,omitempty"`
	Live      bool      `json:"live"`
	Recording bool      `json:"recording"`
	Status    string    `json:"status,omitempty"`
	StartedAt time.Time `json:"started_at"`
	TripID    string    `json:"trip_id,omitempty"`
}

var (
	trackMu   sync.Mutex
	trackSess = map[string]TrackingSession{} // keyed by deviceID for active session
)

type startSessionReq struct {
	DeviceID  string `json:"device_id"`
	Recording bool   `json:"record"`
}

type deviceSessionReq struct {
	DeviceID string `json:"device_id"`
}

// ListAuthSessions lists browser sessions.
func (a *API) ListAuthSessions(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := a.Auth.ListSessions(r.Context(), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	for i := range list {
		if list[i].ID == sess.ID {
			list[i].Current = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

// RevokeAuthSession revokes a browser session.
func (a *API) RevokeAuthSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if err := a.Auth.RevokeSession(r.Context(), sess.OwnerID, id); err != nil {
		writeError(w, err)
		return
	}
	if sess.ID == id {
		middleware.ClearSessionCookie(w, a.Auth.CookieName)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// RotateSession rotates refresh/session token.
func (a *API) RotateSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	token, exp, err := a.Auth.RotateRefresh(r.Context(), sess.ID)
	if err != nil {
		writeError(w, err)
		return
	}
	middleware.SetSessionCookie(w, a.Auth.CookieName, token, exp)
	writeJSON(w, http.StatusOK, map[string]any{"expiresAt": exp})
}

// StartTrackingSession starts a live/recording session after enforcing explicit owner consent.
func (a *API) StartTrackingSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req startSessionReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	if req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "device_id required"},
		})
		return
	}

	liveGranted, err := a.Store.IsConsentGranted(r.Context(), sess.OwnerID, "live_tracking")
	if err != nil {
		writeError(w, err)
		return
	}
	if !liveGranted {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": map[string]any{"code": "consent_denied", "message": "live_tracking consent required"},
		})
		return
	}

	if req.Recording {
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

	if _, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, req.DeviceID); err != nil {
		writeError(w, err)
		return
	}

	now := time.Now().UTC()
	ts := TrackingSession{
		DeviceID:  req.DeviceID,
		OwnerID:   sess.OwnerID,
		Live:      true,
		Recording: req.Recording,
		Status:    "active",
		StartedAt: now,
	}
	if req.Recording {
		tripID := uuid.NewString()
		ts.TripID = tripID
		if err := a.createTripDB(r.Context(), tripID, sess.OwnerID, req.DeviceID, now); err != nil {
			writeError(w, err)
			return
		}
		if a.Redis != nil {
			_ = a.Redis.Set(r.Context(), recordingKeyPrefix+req.DeviceID, tripID, recordingKeyTTL).Err()
		}
		a.resources().PutTrip(Trip{
			ID:             tripID,
			OwnerID:        sess.OwnerID,
			DeviceID:       req.DeviceID,
			Status:         "recording",
			StartedAt:      now,
			PointCount:     0,
			RetentionUntil: now.AddDate(0, 0, defaultTripRetentionDays),
			CreatedAt:      now,
		})
	}
	trackMu.Lock()
	trackSess[req.DeviceID] = ts
	trackMu.Unlock()
	writeJSON(w, http.StatusOK, ts)
}

// PauseTrackingSession pauses recording for a device.
func (a *API) PauseTrackingSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req deviceSessionReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	if req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "device_id required"},
		})
		return
	}
	trackMu.Lock()
	ts, ok := trackSess[req.DeviceID]
	if !ok || ts.OwnerID != sess.OwnerID {
		trackMu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	tripID := ts.TripID
	ts.Status = "paused"
	ts.Recording = false
	ts.Live = true
	if tripID != "" {
		if trip, ok := a.resources().GetTrip(sess.OwnerID, tripID); ok {
			trip.Status = "paused"
			a.resources().PutTrip(trip)
		}
	}
	trackSess[req.DeviceID] = ts
	trackMu.Unlock()

	a.clearRecordingDeviceState(r.Context(), req.DeviceID)
	if tripID != "" {
		if err := a.pauseTripDB(r.Context(), sess.OwnerID, tripID); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, ts)
}

// StopTrackingSession stops a tracking session, clears Redis live/recording keys, and completes the trip in Postgres.
func (a *API) StopTrackingSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req deviceSessionReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	if req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "device_id required"},
		})
		return
	}
	trackMu.Lock()
	ts, ok := trackSess[req.DeviceID]
	if !ok || ts.OwnerID != sess.OwnerID {
		trackMu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	now := time.Now().UTC()
	tripID := ts.TripID
	ts.Status = "stopped"
	ts.Recording = false
	ts.Live = false
	if tripID != "" {
		if trip, ok := a.resources().GetTrip(sess.OwnerID, tripID); ok {
			trip.Status = "stopped"
			trip.EndedAt = &now
			a.resources().PutTrip(trip)
		}
	}
	trackSess[req.DeviceID] = ts
	trackMu.Unlock()

	a.clearRecordingDeviceState(r.Context(), req.DeviceID)
	a.clearLiveDeviceState(r.Context(), req.DeviceID)
	if tripID != "" {
		if err := a.completeTripDB(r.Context(), sess.OwnerID, tripID, now); err != nil {
			writeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, ts)
}

func (a *API) createTripDB(ctx context.Context, tripID, ownerID, deviceID string, startedAt time.Time) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO trips (id, owner_id, device_id, status, started_at, point_count, metadata, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'recording'::trip_status, $4, 0, '{}'::jsonb, $5)
	`, tripID, ownerID, deviceID, startedAt, startedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) pauseTripDB(ctx context.Context, ownerID, tripID string) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trips
		SET metadata = jsonb_set(COALESCE(metadata, '{}'::jsonb), '{paused}', 'true'::jsonb, true)
		WHERE id = $1::uuid AND owner_id = $2::uuid AND status = 'recording'::trip_status
	`, tripID, ownerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) completeTripDB(ctx context.Context, ownerID, tripID string, endedAt time.Time) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trips
		SET status = 'completed'::trip_status, ended_at = COALESCE(ended_at, $3)
		WHERE id = $1::uuid AND owner_id = $2::uuid
	`, tripID, ownerID, endedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) completeDeviceRecordingTripsDB(ctx context.Context, ownerID, deviceID string, endedAt time.Time) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trips
		SET status = 'completed'::trip_status, ended_at = COALESCE(ended_at, $3)
		WHERE owner_id = $1::uuid AND device_id = $2::uuid AND status = 'recording'::trip_status
	`, ownerID, deviceID, endedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) completeOwnerRecordingTripsDB(ctx context.Context, ownerID string, endedAt time.Time) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE trips
		SET status = 'completed'::trip_status, ended_at = COALESCE(ended_at, $2)
		WHERE owner_id = $1::uuid AND status = 'recording'::trip_status
	`, ownerID, endedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

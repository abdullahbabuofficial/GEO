package handlers

import (
	"net/http"
	"sync"
	"time"

	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// TrackingSession is an in-memory live/trip session stub (not browser auth session).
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

// RotateSession rotates refresh/session token conceptually.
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

// StartTrackingSession starts a live/recording session stub.
func (a *API) StartTrackingSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req startSessionReq
	if err := decodeJSON(r, &req); err != nil || req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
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
	if err := decodeJSON(r, &req); err != nil || req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	trackMu.Lock()
	defer trackMu.Unlock()
	ts, ok := trackSess[req.DeviceID]
	if !ok || ts.OwnerID != sess.OwnerID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	ts.Status = "paused"
	ts.Recording = false
	ts.Live = true
	if ts.TripID != "" {
		if trip, ok := a.resources().GetTrip(sess.OwnerID, ts.TripID); ok {
			trip.Status = "paused"
			a.resources().PutTrip(trip)
		}
	}
	trackSess[req.DeviceID] = ts
	writeJSON(w, http.StatusOK, ts)
}

// StopTrackingSession stops a tracking session by device id in body.
func (a *API) StopTrackingSession(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req deviceSessionReq
	if err := decodeJSON(r, &req); err != nil || req.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	trackMu.Lock()
	defer trackMu.Unlock()
	ts, ok := trackSess[req.DeviceID]
	if !ok || ts.OwnerID != sess.OwnerID {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	now := time.Now().UTC()
	ts.Status = "stopped"
	ts.Recording = false
	ts.Live = false
	if ts.TripID != "" {
		if trip, ok := a.resources().GetTrip(sess.OwnerID, ts.TripID); ok {
			trip.Status = "stopped"
			trip.EndedAt = &now
			a.resources().PutTrip(trip)
		}
	}
	trackSess[req.DeviceID] = ts
	writeJSON(w, http.StatusOK, ts)
}

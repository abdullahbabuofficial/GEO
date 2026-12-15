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
	ID        string     `json:"id"`
	DeviceID  string     `json:"deviceId"`
	OwnerID   string     `json:"ownerId"`
	Recording bool       `json:"recording"`
	Status    string     `json:"status"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	TripID    string     `json:"tripId,omitempty"`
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
		ID:        uuid.NewString(),
		DeviceID:  req.DeviceID,
		OwnerID:   sess.OwnerID,
		Recording: req.Recording,
		Status:    "active",
		StartedAt: now,
	}
	if req.Recording {
		ts.TripID = uuid.NewString()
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
	ts.EndedAt = &now
	ts.Recording = false
	trackSess[req.DeviceID] = ts
	writeJSON(w, http.StatusOK, ts)
}

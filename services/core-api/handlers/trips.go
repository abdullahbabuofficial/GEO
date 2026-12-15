package handlers

import (
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const defaultTripRetentionDays = int(privacy.TripPointMinRetention / (24 * time.Hour))

// ListTrips returns owner trips (OpenAPI: { "trips": [...] }).
func (a *API) ListTrips(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	deviceID := r.URL.Query().Get("device_id")
	list := a.resources().ListTrips(sess.OwnerID, deviceID)
	writeJSON(w, http.StatusOK, map[string]any{"trips": list})
}

// CreateTrip creates trip metadata (usually via sessions/start).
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
	if body.DeviceID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "device_id required"},
		})
		return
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
	a.resources().PutTrip(t)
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
	t, ok := a.resources().GetTrip(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// UpdateTrip patches trip status.
func (a *API) UpdateTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	t, ok := a.resources().GetTrip(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	switch body.Status {
	case "recording", "paused", "stopped":
		t.Status = body.Status
		if body.Status == "stopped" && t.EndedAt == nil {
			now := time.Now().UTC()
			t.EndedAt = &now
		}
	case "":
		// no-op
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid status"},
		})
		return
	}
	a.resources().PutTrip(t)
	writeJSON(w, http.StatusOK, t)
}

// DeleteTrip removes a trip.
func (a *API) DeleteTrip(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if !a.resources().DeleteTrip(sess.OwnerID, id) {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TripPoints returns durable trip points (empty until recording pipeline writes them).
func (a *API) TripPoints(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if _, ok := a.resources().GetTrip(sess.OwnerID, id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "trip not found"},
		})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"trip_id": id,
		"points":  []any{},
	})
}

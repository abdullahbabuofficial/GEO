package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// LiveLocations returns live locations (volatile — Redis in production). Auth required.
func (a *API) LiveLocations(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	// Live coords are Redis-only; core-api returns empty list without ingest.
	writeJSON(w, http.StatusOK, map[string]any{
		"devices": []any{},
		"source":  "volatile",
	})
}

// DeviceLocation returns live location for one device. Auth required; no-store via middleware.
func (a *API) DeviceLocation(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, id); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deviceId": id,
		"live":     nil,
		"stale":    true,
	})
}

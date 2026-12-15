package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
)

// ListAlerts returns owner alerts (OpenAPI: { "alerts": [...] }).
func (a *API) ListAlerts(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	includeDismissed, _ := strconv.ParseBool(r.URL.Query().Get("include_dismissed"))
	list := a.resources().ListAlerts(sess.OwnerID, includeDismissed)
	writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
}

// GetAlert returns one alert.
func (a *API) GetAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	al, ok := a.resources().GetAlert(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

// AckAlert acknowledges an alert.
func (a *API) AckAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	now := time.Now().UTC()
	al, ok := a.resources().UpdateAlert(sess.OwnerID, id, func(a *Alert) {
		if a.AckedAt == nil {
			a.AckedAt = &now
		}
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

// DismissAlert dismisses an alert (keeps record with dismissed_at).
func (a *API) DismissAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	now := time.Now().UTC()
	al, ok := a.resources().UpdateAlert(sess.OwnerID, id, func(a *Alert) {
		a.DismissedAt = &now
		if a.AckedAt == nil {
			a.AckedAt = &now
		}
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

package handlers

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

var validConsentPurposes = map[string]bool{
	"live_tracking":           true,
	"trip_recording":          true,
	"camara_enrichment":       true,
	"notifications":           true,
	"notifications_geofence":  true,
	"notifications_trust":     true,
	"notifications_offline":   true,
	"notifications_sim":       true,
}

// ListConsents returns consents (OpenAPI: { "consents": [...] }).
func (a *API) ListConsents(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list := a.resources().ListConsents(sess.OwnerID)
	writeJSON(w, http.StatusOK, map[string]any{"consents": list})
}

// UpsertConsent upserts a consent purpose.
func (a *API) UpsertConsent(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Purpose string `json:"purpose"`
		Granted bool   `json:"granted"`
		Version string `json:"version"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Purpose == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "purpose required"},
		})
		return
	}
	if !validConsentPurposes[body.Purpose] {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid purpose"},
		})
		return
	}
	if body.Version == "" {
		body.Version = "1"
	}
	now := time.Now().UTC()
	existing, ok := a.resources().GetConsent(sess.OwnerID, body.Purpose)
	c := Consent{
		ID:      uuid.NewString(),
		Purpose: body.Purpose,
		Granted: body.Granted,
		Version: body.Version,
	}
	if ok {
		c.ID = existing.ID
	}
	if body.Granted {
		c.GrantedAt = &now
		c.RevokedAt = nil
	} else {
		c.RevokedAt = &now
		if ok {
			c.GrantedAt = existing.GrantedAt
		}
	}
	a.resources().PutConsent(sess.OwnerID, c)
	writeJSON(w, http.StatusOK, c)
}

// GetConsent returns one consent by purpose.
func (a *API) GetConsent(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	purpose := chi.URLParam(r, "purpose")
	c, ok := a.resources().GetConsent(sess.OwnerID, purpose)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "consent not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// RevokeConsent revokes a consent purpose.
func (a *API) RevokeConsent(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	purpose := chi.URLParam(r, "purpose")
	c, ok := a.resources().GetConsent(sess.OwnerID, purpose)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "consent not found"},
		})
		return
	}
	now := time.Now().UTC()
	c.Granted = false
	c.RevokedAt = &now
	a.resources().PutConsent(sess.OwnerID, c)
	w.WriteHeader(http.StatusNoContent)
}

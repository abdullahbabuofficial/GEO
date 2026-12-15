package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/go-chi/chi/v5"
)

var validConsentPurposes = map[string]bool{
	"live_tracking":          true,
	"trip_recording":         true,
	"camara_enrichment":      true,
	"notifications":          true,
	"notifications_geofence": true,
	"notifications_trust":    true,
	"notifications_offline":  true,
	"notifications_sim":      true,
}

func consentDTO(c auth.Consent) Consent {
	return Consent{
		ID:        c.ID,
		Purpose:   c.Purpose,
		Granted:   c.Granted,
		Version:   c.Version,
		GrantedAt: c.GrantedAt,
		RevokedAt: c.RevokedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

// ListConsents returns consents (OpenAPI: { "consents": [...] }).
func (a *API) ListConsents(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := a.Store.ListConsents(r.Context(), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]Consent, 0, len(list))
	for _, c := range list {
		out = append(out, consentDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"consents": out})
}

// UpsertConsent upserts a consent purpose via a.Store and enforces revocations immediately.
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
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "purpose required")
		return
	}
	if body.Purpose == "" {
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
	record := auth.Consent{
		OwnerID:   sess.OwnerID,
		Purpose:   body.Purpose,
		Granted:   body.Granted,
		Version:   body.Version,
		UpdatedAt: now,
	}
	if body.Granted {
		record.GrantedAt = &now
	} else {
		record.RevokedAt = &now
	}

	if err := a.Store.UpsertConsent(r.Context(), record); err != nil {
		writeError(w, err)
		return
	}
	if !body.Granted {
		a.enforceConsentRevocation(r.Context(), sess.OwnerID, body.Purpose)
	}

	a.appendAudit(r.Context(), sess.OwnerID, "owner", "consent.updated", "consent", body.Purpose, map[string]any{
		"purpose": body.Purpose,
		"granted": body.Granted,
		"version": body.Version,
	})

	saved, err := a.Store.GetConsent(r.Context(), sess.OwnerID, body.Purpose)
	if err != nil {
		writeJSON(w, http.StatusOK, consentDTO(record))
		return
	}
	writeJSON(w, http.StatusOK, consentDTO(*saved))
}

// GetConsent returns one consent by purpose.
func (a *API) GetConsent(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	purpose := chi.URLParam(r, "purpose")
	c, err := a.Store.GetConsent(r.Context(), sess.OwnerID, purpose)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "consent not found"},
			})
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, consentDTO(*c))
}

// RevokeConsent revokes a consent purpose and immediately clears live/recording state.
func (a *API) RevokeConsent(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	purpose := chi.URLParam(r, "purpose")
	if err := a.Store.RevokeConsent(r.Context(), sess.OwnerID, purpose); err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "consent not found"},
			})
			return
		}
		writeError(w, err)
		return
	}
	a.enforceConsentRevocation(r.Context(), sess.OwnerID, purpose)
	a.appendAudit(r.Context(), sess.OwnerID, "owner", "consent.revoked", "consent", purpose, map[string]any{
		"purpose": purpose,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) enforceConsentRevocation(ctx context.Context, ownerID, purpose string) {
	devices, err := a.Store.ListDevices(ctx, ownerID)
	if err != nil {
		devices = nil
	}
	switch purpose {
	case "live_tracking":
		for _, d := range devices {
			a.clearLiveDeviceState(ctx, d.ID)
		}
		trackMu.Lock()
		for id, ts := range trackSess {
			if ts.OwnerID == ownerID {
				ts.Live = false
				if !ts.Recording {
					ts.Status = "stopped"
				}
				trackSess[id] = ts
			}
		}
		trackMu.Unlock()
	case "trip_recording":
		for _, d := range devices {
			a.clearRecordingDeviceState(ctx, d.ID)
		}
		now := time.Now().UTC()
		trackMu.Lock()
		for id, ts := range trackSess {
			if ts.OwnerID == ownerID && ts.Recording {
				ts.Recording = false
				if !ts.Live {
					ts.Status = "stopped"
				}
				if ts.TripID != "" {
					if trip, ok := a.resources().GetTrip(ownerID, ts.TripID); ok {
						trip.Status = "stopped"
						trip.EndedAt = &now
						a.resources().PutTrip(trip)
					}
				}
				trackSess[id] = ts
			}
		}
		trackMu.Unlock()
		_ = a.completeOwnerRecordingTripsDB(ctx, ownerID, now)
	}
}

func (a *API) clearLiveDeviceState(ctx context.Context, deviceID string) {
	if a.Redis != nil {
		_ = a.Redis.Del(ctx, liveKeyPrefix+deviceID).Err()
	}
	if a.ClearLiveDevice != nil {
		_ = a.ClearLiveDevice(ctx, deviceID)
	}
}

func (a *API) clearRecordingDeviceState(ctx context.Context, deviceID string) {
	if a.Redis != nil {
		_ = a.Redis.Del(ctx, recordingKeyPrefix+deviceID).Err()
	}
}

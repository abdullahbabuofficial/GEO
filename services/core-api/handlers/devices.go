package handlers

import (
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/go-chi/chi/v5"
)

func deviceDTO(d *auth.Device) map[string]any {
	out := map[string]any{
		"id":         d.ID,
		"device_id":  d.ID,
		"label":      d.Label,
		"platform":   d.Platform,
		"status":     d.Status,
		"created_at": d.CreatedAt,
	}
	if d.LastSeenAt != nil {
		out["last_seen_at"] = d.LastSeenAt
	}
	if d.RevokedAt != nil {
		out["revoked_at"] = d.RevokedAt
	}
	if len(d.DevicePublicKey) > 0 {
		out["has_device_public_key"] = true
	}
	return out
}

// EnrollStart starts device enrollment (QR + expiring token).
func (a *API) EnrollStart(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req auth.EnrollStartRequest
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	res, err := a.Auth.StartEnrollment(r.Context(), sess.OwnerID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// EnrollConfirm confirms enrollment from the device.
// Returns device_id + one-time device_token/ingest_secret for native clients.
func (a *API) EnrollConfirm(w http.ResponseWriter, r *http.Request) {
	var req auth.EnrollConfirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	res, err := a.Auth.ConfirmEnrollment(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	out := deviceDTO(&res.Device)
	out["device_id"] = res.DeviceID
	out["device_token"] = res.DeviceToken
	if res.IngestSecret != "" {
		out["ingest_secret"] = res.IngestSecret
	}
	writeJSON(w, http.StatusOK, out)
}

// ListDevices lists enrolled devices.
func (a *API) ListDevices(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	list, err := a.Auth.ListDevices(r.Context(), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for i := range list {
		items = append(items, deviceDTO(&list[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": items})
}

// GetDevice returns one device.
func (a *API) GetDevice(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	d, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, deviceDTO(d))
}

// RevokeDevice revokes a device, clears volatile Redis live/recording state, completes active trips, and audits revocation.
func (a *API) RevokeDevice(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	d, err := a.Auth.RevokeDevice(r.Context(), sess.OwnerID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	a.clearLiveDeviceState(r.Context(), id)
	a.clearRecordingDeviceState(r.Context(), id)
	_ = a.completeDeviceRecordingTripsDB(r.Context(), sess.OwnerID, id, time.Now().UTC())
	a.appendAudit(r.Context(), sess.OwnerID, "owner", "device.revoked", "device", id, nil)
	writeJSON(w, http.StatusOK, deviceDTO(d))
}

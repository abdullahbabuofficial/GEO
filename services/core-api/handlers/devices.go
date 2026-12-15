package handlers

import (
	"net/http"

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
	_ = decodeJSON(r, &req)
	res, err := a.Auth.StartEnrollment(r.Context(), sess.OwnerID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// EnrollConfirm confirms enrollment from the device.
// Returns device_id + one-time device_token for native clients.
func (a *API) EnrollConfirm(w http.ResponseWriter, r *http.Request) {
	var req auth.EnrollConfirmRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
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

// RevokeDevice revokes a device and clears volatile live:device:{id} state.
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
	if a.ClearLiveDevice != nil {
		_ = a.ClearLiveDevice(r.Context(), id)
	} else if a.Redis != nil {
		_ = a.Redis.Del(r.Context(), "live:device:"+id).Err()
	}
	writeJSON(w, http.StatusOK, deviceDTO(d))
}

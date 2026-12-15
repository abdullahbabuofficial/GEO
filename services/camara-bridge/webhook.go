package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// CloudEvent is a minimal CloudEvents 1.0 JSON envelope used by
// Geofencing Subscriptions 0.6.0 notifications (CAMARA r4.3).
type CloudEvent struct {
	SpecVersion string          `json:"specversion"`
	ID          string          `json:"id"`
	Source      string          `json:"source"`
	Type        string          `json:"type"`
	Time        string          `json:"time"`
	Data        json.RawMessage `json:"data"`
}

func (s *Server) handleCamaraWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read failed"})
		return
	}
	if !verifyHMAC(s.cfg.WebhookSecret, body, r.Header.Get("X-Camara-Signature")) {
		s.log.Warn("camara webhook auth failed")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}

	var ce CloudEvent
	if err := json.Unmarshal(body, &ce); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid cloud event"})
		return
	}
	eventID := ce.ID
	if eventID == "" {
		eventID = r.Header.Get("Ce-Id")
	}
	eventType := ce.Type
	if eventType == "" {
		eventType = r.Header.Get("Ce-Type")
	}
	if eventID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing event id"})
		return
	}

	dup, err := s.deduper.Seen(r.Context(), eventID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "dedup failed"})
		return
	}
	if dup {
		writeJSON(w, http.StatusOK, map[string]any{"status": "duplicate", "eventId": eventID})
		return
	}

	evidenceType := mapGeofenceEventType(eventType)
	mode := ModeSimulator
	if s.cfg.Mode == ModeProvider {
		mode = ModeProvider
	}
	// Prefer explicit mode from payload data when present.
	var dataObj map[string]any
	_ = json.Unmarshal(ce.Data, &dataObj)
	if dataObj != nil {
		if m, ok := dataObj["mode"].(string); ok && m != "" {
			if m == "simulated" {
				mode = "simulated"
			} else {
				mode = ModeProvider
			}
		}
	}

	subID := ""
	deviceRef := ""
	if dataObj != nil {
		if v, ok := dataObj["subscriptionId"].(string); ok {
			subID = v
		}
		if device, ok := dataObj["device"].(map[string]any); ok {
			// Hash/opaque: store a truncated non-reversible ref placeholder — do not log phone.
			if _, ok := device["phoneNumber"].(string); ok {
				deviceRef = "device:" + eventID[:8]
			}
		}
	}

	observed := time.Now().UTC()
	if ce.Time != "" {
		if t, err := time.Parse(time.RFC3339Nano, ce.Time); err == nil {
			observed = t
		} else if t, err := time.Parse(time.RFC3339, ce.Time); err == nil {
			observed = t
		}
	}

	ev := NetworkEvidence{
		EventID:      eventID,
		EvidenceType: evidenceType,
		Mode:         modeLabel(mode),
		DeviceRef:    deviceRef,
		Subscription: subID,
		ObservedAt:   observed,
		Attributes: map[string]string{
			"ce_type": eventType,
			"source":  ce.Source,
		},
	}
	if err := s.evidence.IngestNetworkEvidence(r.Context(), ev); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "evidence ingest failed"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "accepted",
		"eventId": eventID,
		"mode":    ev.Mode,
	})
}

func mapGeofenceEventType(t string) string {
	switch t {
	case "org.camaraproject.geofencing.v0.area-entered":
		return "geofence_enter"
	case "org.camaraproject.geofencing.v0.area-left":
		return "geofence_exit"
	default:
		return "camara_event"
	}
}

func modeLabel(mode string) string {
	if mode == ModeProvider || mode == "provider" {
		return "provider"
	}
	return "simulated"
}

func verifyHMAC(secret string, body []byte, header string) bool {
	if secret == "" {
		return false
	}
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(expected, got)
}

func signHMAC(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

package main

import (
	"context"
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
	providerName := normalizeProvider(s.cfg.Mode)
	if s.provider != nil {
		providerName = normalizeProvider(s.provider.Mode())
	}

	if s.cfg.WebhookSecret == "" {
		s.log.Error("CAMARA_WEBHOOK_SECRET unset; rejecting all webhooks")
		s.recordWebhookMetric(providerName, "unconfigured")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "webhook_secret_unconfigured",
		})
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.recordWebhookMetric(providerName, "bad_request")
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read failed"})
		return
	}
	if !verifyHMAC(s.cfg.WebhookSecret, body, r.Header.Get("X-Camara-Signature")) {
		s.log.Warn("camara webhook auth failed")
		s.recordWebhookMetric(providerName, "unauthorized")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid signature"})
		return
	}

	var ce CloudEvent
	if err := json.Unmarshal(body, &ce); err != nil {
		s.recordWebhookMetric(providerName, "bad_request")
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid cloud event"})
		return
	}
	eventID := strings.TrimSpace(ce.ID)
	if eventID == "" {
		eventID = strings.TrimSpace(r.Header.Get("Ce-Id"))
	}
	eventType := strings.TrimSpace(ce.Type)
	if eventType == "" {
		eventType = strings.TrimSpace(r.Header.Get("Ce-Type"))
	}
	if eventID == "" {
		s.recordWebhookMetric(providerName, "bad_request")
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing event id"})
		return
	}

	var dataObj map[string]any
	_ = json.Unmarshal(ce.Data, &dataObj)

	ownerID := ""
	subID := ""
	deviceRef := ""
	if dataObj != nil {
		if v, ok := dataObj["ownerId"].(string); ok {
			ownerID = strings.TrimSpace(v)
		} else if v, ok := dataObj["owner_id"].(string); ok {
			ownerID = strings.TrimSpace(v)
		}
		if v, ok := dataObj["subscriptionId"].(string); ok {
			subID = v
		}
		if device, ok := dataObj["device"].(map[string]any); ok {
			// Opaque truncated ref — never log phone numbers.
			if _, ok := device["phoneNumber"].(string); ok {
				deviceRef = "device:" + truncateID(eventID, 8)
			}
		}
	}

	sum := sha256.Sum256(body)
	claimed, err := s.deduper.TryClaim(r.Context(), providerName, eventID, ownerID, sum[:])
	if err != nil {
		s.log.Error("camara webhook dedup failed", "event_id", eventID, "err", err)
		s.recordWebhookMetric(providerName, "error")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "dedup failed"})
		return
	}
	if !claimed {
		s.recordWebhookMetric(providerName, "duplicate")
		writeJSON(w, http.StatusOK, map[string]any{"status": "duplicate", "eventId": eventID})
		return
	}

	evidenceType := mapGeofenceEventType(eventType)

	// CAMARA_MODE=simulator always forces evidence label "simulated",
	// regardless of any mode field in the payload.
	mode := ModeSimulator
	if s.cfg.Mode == ModeProvider {
		mode = ModeProvider
		if dataObj != nil {
			if m, ok := dataObj["mode"].(string); ok && m == "simulated" {
				mode = ModeSimulator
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
		Provider:     providerName,
		OwnerID:      ownerID,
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

	releaseClaim := func() {
		relCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if relErr := s.deduper.Release(relCtx, providerName, eventID); relErr != nil {
			s.log.Warn("camara webhook claim release failed", "event_id", eventID, "err", relErr)
		}
	}

	// Enforce camara_enrichment consent when a ConsentChecker is configured.
	if s.ConsentChecker != nil {
		granted, err := s.ConsentChecker(r.Context(), ownerID)
		if err != nil {
			releaseClaim()
			s.log.Error("camara consent check failed", "event_id", eventID, "err", err)
			s.recordWebhookMetric(providerName, "error")
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "consent check failed"})
			return
		}
		if !granted {
			if err := s.evidence.RecordRejectedEvidence(r.Context(), ev, "consent_denied"); err != nil {
				releaseClaim()
				s.log.Error("failed recording rejected evidence", "event_id", eventID, "err", err)
				s.recordWebhookMetric(providerName, "error")
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "evidence record failed"})
				return
			}
			s.recordWebhookMetric(providerName, "consent_denied")
			writeJSON(w, http.StatusOK, map[string]any{
				"status":   "consent_denied",
				"accepted": false,
				"reason":   "consent_denied",
				"eventId":  eventID,
				"mode":     ev.Mode,
			})
			return
		}
	}

	if err := s.evidence.IngestNetworkEvidence(r.Context(), ev); err != nil {
		releaseClaim()
		s.log.Error("camara evidence ingest failed", "event_id", eventID, "err", err)
		s.recordWebhookMetric(providerName, "error")
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "evidence ingest failed"})
		return
	}

	s.recordWebhookMetric(providerName, "accepted")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "accepted",
		"eventId": eventID,
		"mode":    ev.Mode,
	})
}

func (s *Server) recordWebhookMetric(provider, status string) {
	if s.metrics == nil {
		return
	}
	s.metrics.WebhookEventsTotal.WithLabelValues(s.metrics.Service, provider, status).Inc()
}

func truncateID(id string, n int) string {
	if n <= 0 || len(id) <= n {
		return id
	}
	return id[:n]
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

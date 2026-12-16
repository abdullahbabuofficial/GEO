package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/confidence"
)

const camaraEvidenceWindow = 15 * time.Minute

// CamaraEvidenceRecord is a persisted carrier/simulator evidence row used to enrich
// advisory trust assessments when camara_enrichment consent is granted.
type CamaraEvidenceRecord struct {
	DeviceID   string
	Provider   string
	EventType  string
	Simulated  bool
	Payload    map[string]any
	ObservedAt time.Time
}

// TrustAssessments returns advisory trust assessments for devices with live evidence.
// GET /api/v1/trust — OpenAPI TrustAssessment list.
func (a *API) TrustAssessments(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	deviceFilter := strings.TrimSpace(r.URL.Query().Get("device_id"))
	now := time.Now().UTC()
	points, err := a.loadLivePoints(r.Context(), sess.OwnerID, now)
	if err != nil {
		writeLiveReadError(w, err)
		return
	}

	var camaraRows []CamaraEvidenceRecord
	if a.DB != nil && len(points) > 0 {
		camaraGranted := false
		if a.Store != nil {
			if granted, err := a.Store.IsConsentGranted(r.Context(), sess.OwnerID, "camara_enrichment"); err == nil && granted {
				camaraGranted = true
			}
		}
		if camaraGranted {
			if rows, err := a.listRecentCamaraEvidenceDB(r.Context(), sess.OwnerID, now.Add(-camaraEvidenceWindow)); err == nil {
				camaraRows = rows
			}
		}
	}

	mode := a.camaraMode()
	items := make([]confidence.Assessment, 0, len(points))
	for _, pt := range points {
		if deviceFilter != "" && pt.DeviceID != deviceFilter {
			continue
		}
		in := confidence.AssessInput{
			DeviceID:   pt.DeviceID,
			CamaraMode: mode,
			Input: confidence.Input{
				AccuracyM:  pt.AccuracyM,
				ObservedAt: &pt.RecordedAt,
				ReceivedAt: &pt.ReceivedAt,
				Mocked:     pt.Mocked,
			},
		}
		ApplyCamaraEvidence(&in, camaraRows, pt.DeviceID, len(points), mode)
		items = append(items, confidence.Assess(in, now))
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"assessments":  items,
		"generated_at": now,
	})
}

func (a *API) listRecentCamaraEvidenceDB(ctx context.Context, ownerID string, since time.Time) ([]CamaraEvidenceRecord, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT CASE
		         WHEN ce.device_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
		           THEN ce.device_id
		         ELSE COALESCE(cs.device_id::text, ce.device_id)
		       END AS resolved_device_id,
		       ce.provider, ce.event_type, ce.simulated, ce.payload, ce.observed_at
		FROM camara_evidence ce
		LEFT JOIN LATERAL (
			SELECT s.device_id
			FROM camara_subscriptions s
			WHERE s.owner_id = ce.owner_id
			  AND s.provider = ce.provider
			  AND s.device_id IS NOT NULL
			  AND s.status != 'deleted'::camara_subscription_status
			  AND (
			       s.external_id = ce.device_id
			    OR s.id::text = ce.device_id
			    OR s.external_id = ce.payload->>'subscriptionId'
			    OR s.external_id = ce.payload->'attributes'->>'subscription_id'
			  )
			ORDER BY s.updated_at DESC
			LIMIT 1
		) cs ON TRUE
		WHERE ce.owner_id = $1::uuid
		  AND ce.accepted = TRUE
		  AND ce.observed_at >= $2
		ORDER BY ce.observed_at DESC
		LIMIT 200
	`, ownerID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CamaraEvidenceRecord, 0)
	for rows.Next() {
		var (
			rec        CamaraEvidenceRecord
			payloadRaw []byte
		)
		if err := rows.Scan(
			&rec.DeviceID,
			&rec.Provider,
			&rec.EventType,
			&rec.Simulated,
			&payloadRaw,
			&rec.ObservedAt,
		); err != nil {
			return nil, err
		}
		rec.ObservedAt = rec.ObservedAt.UTC()
		if len(payloadRaw) > 0 {
			var p map[string]any
			if err := json.Unmarshal(payloadRaw, &p); err == nil {
				rec.Payload = p
			}
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// ApplyCamaraEvidence maps recent accepted CAMARA evidence rows into confidence.AssessInput.
// Evidence is only attached when explicitly mapped to the enrolled deviceID (UUID or
// subscription-resolved device_id). Simulated evidence always forces CamaraMode="simulator"
// so Simulated vs Provider labeling remains unmistakable, and UNKNOWN/unverified carrier
// notifications never fabricate affirmative network agreement.
func ApplyCamaraEvidence(in *confidence.AssessInput, rows []CamaraEvidenceRecord, deviceID string, _ int, envMode string) {
	if in == nil || len(rows) == 0 || strings.TrimSpace(deviceID) == "" {
		return
	}

	matched := make([]CamaraEvidenceRecord, 0)
	for _, r := range rows {
		if r.DeviceID == deviceID {
			matched = append(matched, r)
		}
	}
	if len(matched) == 0 {
		return
	}

	var (
		netAgree     *bool
		recentSwap   *bool
		anySimulated bool
		used         bool
	)

	for _, ev := range matched {
		et := strings.ToLower(strings.TrimSpace(ev.EventType))
		switch et {
		case "sim_swap":
			if recentSwap == nil {
				swapped, ok := extractSimSwapBool(ev.Payload)
				if !ok {
					swapped = true
				}
				v := swapped
				recentSwap = &v
				used = true
				if ev.Simulated || strings.EqualFold(ev.Provider, "simulator") {
					anySimulated = true
				}
			}
		default:
			if netAgree == nil {
				agree, ok := extractNetworkAgreement(et, ev.Payload)
				if ok {
					v := agree
					netAgree = &v
					used = true
					if ev.Simulated || strings.EqualFold(ev.Provider, "simulator") {
						anySimulated = true
					}
				}
			}
		}
	}

	if !used {
		return
	}
	in.NetworkAgreement = netAgree
	in.RecentSIMSwap = recentSwap

	if anySimulated || strings.ToLower(strings.TrimSpace(envMode)) != "provider" {
		in.CamaraMode = "simulator"
	} else {
		in.CamaraMode = "provider"
	}
}

func extractNetworkAgreement(eventType string, payload map[string]any) (bool, bool) {
	if state, agree := lookupVerificationResult(payload); state != verificationResultAbsent {
		if state == verificationResultUnknown {
			return false, false
		}
		return agree, true
	}
	if v, ok := lookupBoolField(payload, "network_agreement", "networkAgreement", "match", "verified"); ok {
		return v, true
	}
	if attrs, ok := payload["attributes"].(map[string]any); ok {
		if state, agree := lookupVerificationResult(attrs); state != verificationResultAbsent {
			if state == verificationResultUnknown {
				return false, false
			}
			return agree, true
		}
		if v, ok := lookupBoolField(attrs, "network_agreement", "networkAgreement", "match", "verified"); ok {
			return v, true
		}
	}
	// Only explicit geofencing enter/exit events carry area-match semantics on their own.
	// Generic camara_event notifications (or UNKNOWN verification results) must leave
	// NetworkAgreement unset rather than fabricating affirmative location agreement.
	switch eventType {
	case "geofence_enter", "geofence_exit":
		return true, true
	default:
		return false, false
	}
}

type verificationResultState int

const (
	verificationResultAbsent verificationResultState = iota
	verificationResultKnown
	verificationResultUnknown
)

func lookupVerificationResult(m map[string]any) (verificationResultState, bool) {
	if m == nil {
		return verificationResultAbsent, false
	}
	for _, k := range []string{"verificationResult", "verification_result"} {
		if raw, exists := m[k]; exists {
			if s, ok := raw.(string); ok {
				switch strings.ToUpper(strings.TrimSpace(s)) {
				case "TRUE", "PARTIAL":
					return verificationResultKnown, true
				case "FALSE":
					return verificationResultKnown, false
				case "UNKNOWN":
					return verificationResultUnknown, false
				}
			}
		}
	}
	return verificationResultAbsent, false
}

func extractSimSwapBool(payload map[string]any) (bool, bool) {
	if v, ok := lookupBoolField(payload, "swapped", "recent_sim_swap", "recentSimSwap"); ok {
		return v, true
	}
	if attrs, ok := payload["attributes"].(map[string]any); ok {
		if v, ok := lookupBoolField(attrs, "swapped", "recent_sim_swap", "recentSimSwap"); ok {
			return v, true
		}
	}
	return false, false
}

func lookupBoolField(m map[string]any, keys ...string) (bool, bool) {
	if m == nil {
		return false, false
	}
	for _, k := range keys {
		raw, exists := m[k]
		if !exists {
			continue
		}
		switch v := raw.(type) {
		case bool:
			return v, true
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "1", "yes":
				return true, true
			case "false", "0", "no":
				return false, true
			}
		}
	}
	return false, false
}

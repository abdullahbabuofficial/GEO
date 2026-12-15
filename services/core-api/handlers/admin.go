package handlers

import (
	"net/http"
	"os"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/privacy"
)

const defaultAuditRetentionDays = int(privacy.AuditLogMinRetention / (24 * time.Hour))

func (a *API) auditAdminAccess(r *http.Request) {
	if sess, err := requireSession(r); err == nil {
		a.appendAudit(r.Context(), sess.OwnerID, "owner", "admin.access", "admin", r.URL.Path, map[string]any{
			"method": r.Method,
			"path":   r.URL.Path,
		})
	}
}

// AdminHealth returns dependency health aggregate (OpenAPI AdminHealth) using
// live, concurrent, timeout-bounded, cached health probes.
func (a *API) AdminHealth(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	snap := a.healthProber().Probe(r.Context(), a.DB, a.Redis)
	writeJSON(w, http.StatusOK, snap)
}

// AdminCarriers returns carrier / CAMARA mode status.
func (a *API) AdminCarriers(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	mode := os.Getenv("CAMARA_MODE")
	if mode == "" {
		mode = "simulator"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            mode,
		"label_policy":    "Simulated vs Provider labeling is mandatory",
		"upstream_status": "unset",
	})
}

// AdminAudit returns hash-chained audit events and chain verification status.
func (a *API) AdminAudit(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	events, verified, err := a.Store.ListAuditEvents(r.Context(), sess.OwnerID, 100)
	if err != nil {
		writeError(w, err)
		return
	}
	if events == nil {
		events = []auth.AuditEvent{}
	}
	chainStatus := "empty"
	if len(events) > 0 {
		if verified {
			chainStatus = "verified"
		} else {
			chainStatus = "integrity_failed"
		}
	}
	a.auditAdminAccess(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"events":       events,
		"chain_status": chainStatus,
	})
}

// AdminConfig returns non-secret runtime config with honest field encryption reporting.
func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	ttl := int(a.liveTTL().Seconds())
	if ttl <= 0 {
		ttl = 90
	}
	mode := os.Getenv("CAMARA_MODE")
	if mode == "" {
		mode = "simulator"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"live_location_ttl_seconds":   ttl,
		"trip_retention_days":         defaultTripRetentionDays,
		"audit_retention_days":        defaultAuditRetentionDays,
		"backup_retention_days":       7,
		"camara_mode":                 mode,
		"field_encryption_configured": false,
		"field_encryption_active":     false,
		"secrets_configured": map[string]bool{
			"GEO_OWNER_BOOTSTRAP_TOKEN": os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN") != "",
			"CAMARA_WEBHOOK_SECRET":     os.Getenv("CAMARA_WEBHOOK_SECRET") != "",
		},
	})
}

func (a *API) AdminSubscriptions(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": []any{}})
}

func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	writeJSON(w, http.StatusOK, map[string]any{"events": []any{}})
}

func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	now := time.Now().UTC()
	writeJSON(w, http.StatusOK, map[string]any{
		"window_start":          now.Add(-time.Hour),
		"window_end":            now,
		"ingest_points_per_sec": 0,
		"live_ws_clients":       0,
		"alert_rate_per_hour":   0,
		"webhook_failures":      0,
	})
}

func (a *API) AdminBackups(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	writeJSON(w, http.StatusOK, map[string]any{"backups": []any{}})
}

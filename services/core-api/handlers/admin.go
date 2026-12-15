package handlers

import (
	"net/http"
	"os"
	"time"
)

// AdminHealth returns dependency health aggregate (OpenAPI AdminHealth).
func (a *API) AdminHealth(w http.ResponseWriter, r *http.Request) {
	checked := time.Now().UTC()
	components := []map[string]any{
		{"name": "core-api", "status": "ok"},
		{"name": "ingest-gateway", "status": "unknown", "detail": "not probed"},
		{"name": "camara-bridge", "status": "unknown", "detail": "not probed"},
	}

	pgStatus := "down"
	if a.DB != nil {
		pgStatus = "ok"
		if err := a.DB.Ping(r.Context()); err != nil {
			pgStatus = "down"
		}
	} else {
		pgStatus = "degraded"
	}
	components = append(components, map[string]any{"name": "postgres", "status": pgStatus})

	redisStatus := "down"
	if a.Redis != nil {
		if err := a.Redis.Ping(r.Context()).Err(); err == nil {
			redisStatus = "ok"
		}
	} else {
		redisStatus = "degraded"
	}
	components = append(components, map[string]any{"name": "redis", "status": redisStatus})
	components = append(components, map[string]any{"name": "camara-upstream", "status": "degraded", "detail": "not probed"})

	overall := "ok"
	for _, c := range components {
		if c["status"] == "down" {
			overall = "down"
			break
		}
		if c["status"] == "degraded" && overall == "ok" {
			overall = "degraded"
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":     overall,
		"checked_at": checked,
		"components": components,
		"version":    os.Getenv("GEO_VERSION"),
	})
}

// AdminCarriers returns carrier / CAMARA mode status.
func (a *API) AdminCarriers(w http.ResponseWriter, r *http.Request) {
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

// AdminAudit returns audit page stub.
func (a *API) AdminAudit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"events":       []any{},
		"chain_status": "unverified",
	})
}

// AdminConfig returns non-secret runtime config.
func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	ttl := int(a.liveTTL().Seconds())
	if ttl <= 0 {
		ttl = 90
	}
	mode := os.Getenv("CAMARA_MODE")
	if mode == "" {
		mode = "simulator"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"live_location_ttl_seconds": ttl,
		"trip_retention_days":       defaultTripRetentionDays,
		"audit_retention_days":      90,
		"backup_retention_days":     7,
		"camara_mode":               mode,
		"secrets_configured": map[string]bool{
			"GEO_OWNER_BOOTSTRAP_TOKEN": os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN") != "",
			"FIELD_ENCRYPTION_KEY":      os.Getenv("FIELD_ENCRYPTION_KEY") != "",
			"CAMARA_WEBHOOK_SECRET":     os.Getenv("CAMARA_WEBHOOK_SECRET") != "",
		},
	})
}

func (a *API) AdminSubscriptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": []any{}})
}

func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": []any{}})
}

func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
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
	writeJSON(w, http.StatusOK, map[string]any{"backups": []any{}})
}

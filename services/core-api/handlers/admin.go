package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	defaultAuditRetentionDays  = int(privacy.AuditLogMinRetention / (24 * time.Hour))
	defaultBackupRetentionDays = 7
	redisLiveWSClientsKey      = "metrics:live_ws_clients"
	redisIngestPointsPrefix    = "metrics:ingest_points:"
	upstreamSubTimeout         = 12 * time.Second
)

var processStartedAt = time.Now().UTC()

var allowedBackupExts = map[string]bool{
	".sql":  true,
	".gz":   true,
	".enc":  true,
	".tar":  true,
	".zst":  true,
	".bak":  true,
	".age":  true,
	".dump": true,
}

func (a *API) camaraMode() string {
	mode := strings.ToLower(strings.TrimSpace(a.HealthProbes.CamaraMode))
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(os.Getenv("CAMARA_MODE")))
	}
	if mode != "provider" {
		return "simulator"
	}
	return "provider"
}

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

// AdminCarriers returns carrier / CAMARA mode status derived honestly from the live health prober.
func (a *API) AdminCarriers(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	snap := a.healthProber().Probe(r.Context(), a.DB, a.Redis)

	mode := a.camaraMode()
	upstreamStatus := "unset"
	simulated := mode != "provider"
	checkedAt := snap.CheckedAt

	for _, c := range snap.Components {
		if c.Name == "camara-upstream" {
			upstreamStatus = c.Status
			simulated = c.Simulated
			if c.CheckedAt != "" {
				checkedAt = c.CheckedAt
			}
			break
		}
	}
	if simulated {
		mode = "simulator"
	} else {
		mode = "provider"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            mode,
		"label_policy":    "Simulated vs Provider labeling is mandatory",
		"upstream_status": upstreamStatus,
		"simulated":       simulated,
		"checked_at":      checkedAt,
	})
}

// AdminAudit returns hash-chained audit events and chain verification status.
func (a *API) AdminAudit(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	limit := parseClampedLimit(r.URL.Query().Get("limit"), 50, 200)
	var beforeID int64
	if rawCursor := strings.TrimSpace(r.URL.Query().Get("cursor")); rawCursor != "" {
		parsed, parseErr := strconv.ParseInt(rawCursor, 10, 64)
		if parseErr != nil || parsed <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": "invalid cursor"},
			})
			return
		}
		beforeID = parsed
	}

	var (
		events     []auth.AuditEvent
		nextCursor int64
		verified   bool
	)
	if pager, ok := a.Store.(auth.AuditPager); ok {
		events, nextCursor, verified, err = pager.ListAuditEventsPage(r.Context(), sess.OwnerID, limit, beforeID)
	} else {
		events, verified, err = a.Store.ListAuditEvents(r.Context(), sess.OwnerID, limit)
	}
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
	out := map[string]any{
		"events":       events,
		"chain_status": chainStatus,
	}
	if nextCursor > 0 {
		out["next_cursor"] = strconv.FormatInt(nextCursor, 10)
	}
	writeJSON(w, http.StatusOK, out)
}

// AdminConfig returns non-secret runtime config with honest field encryption reporting.
func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	ttl := int(a.liveTTL().Seconds())
	if ttl <= 0 {
		ttl = 90
	}
	mode := a.camaraMode()
	writeJSON(w, http.StatusOK, map[string]any{
		"live_location_ttl_seconds":   ttl,
		"trip_retention_days":         defaultTripRetentionDays,
		"audit_retention_days":        defaultAuditRetentionDays,
		"backup_retention_days":       defaultBackupRetentionDays,
		"camara_mode":                 mode,
		"field_encryption_configured": false,
		"field_encryption_active":     false,
		"secrets_configured": map[string]bool{
			"GEO_OWNER_BOOTSTRAP_TOKEN": os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN") != "",
			"CAMARA_WEBHOOK_SECRET":     os.Getenv("CAMARA_WEBHOOK_SECRET") != "",
		},
	})
}

// AdminSubscriptions lists active/non-deleted CAMARA subscriptions for the owner.
func (a *API) AdminSubscriptions(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	a.auditAdminAccess(r)

	if a.DB != nil {
		list, err := a.listAdminSubscriptionsDB(r.Context(), sess.OwnerID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"subscriptions": list})
		return
	}
	list := a.resources().ListSubscriptions(sess.OwnerID)
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": list})
}

// CreateAdminSubscription creates a CAMARA subscription, forcing simulated=true whenever CAMARA_MODE != "provider".
func (a *API) CreateAdminSubscription(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}

	var body struct {
		DeviceID    string   `json:"device_id"`
		EventType   string   `json:"event_type"`
		CallbackURL string   `json:"callback_url"`
		Provider    string   `json:"provider"`
		Simulated   *bool    `json:"simulated"`
		PhoneNumber string   `json:"phone_number"`
		Latitude    *float64 `json:"latitude"`
		Longitude   *float64 `json:"longitude"`
		RadiusM     *float64 `json:"radius_m"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}

	body.EventType = strings.TrimSpace(body.EventType)
	body.DeviceID = strings.TrimSpace(body.DeviceID)
	body.CallbackURL = strings.TrimSpace(body.CallbackURL)
	body.Provider = strings.TrimSpace(body.Provider)
	body.PhoneNumber = strings.TrimSpace(body.PhoneNumber)

	if body.EventType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "event_type is required"},
		})
		return
	}
	if body.DeviceID != "" {
		if _, err := uuid.Parse(body.DeviceID); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": "device_id must be a valid UUID"},
			})
			return
		}
		if a.Auth != nil {
			if _, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, body.DeviceID); err != nil {
				writeError(w, err)
				return
			}
		}
	}
	if body.CallbackURL != "" {
		if err := validateProbeURL(body.CallbackURL); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": "callback_url must be a valid http(s) URL without credentials"},
			})
			return
		}
	}
	hasValidArea := body.Latitude != nil && body.Longitude != nil && body.RadiusM != nil &&
		*body.Latitude >= -90 && *body.Latitude <= 90 &&
		*body.Longitude >= -180 && *body.Longitude <= 180 &&
		*body.RadiusM > 0
	if (body.Latitude != nil || body.Longitude != nil || body.RadiusM != nil) && !hasValidArea {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "latitude, longitude, and positive radius_m must all be valid when area is specified"},
		})
		return
	}

	mode := a.camaraMode()
	// Always force simulated=true whenever CAMARA_MODE != "provider".
	simulated := true
	if mode == "provider" {
		if body.Simulated != nil {
			simulated = *body.Simulated
		} else {
			simulated = false
		}
	}
	subMode := "simulator"
	if !simulated {
		subMode = "provider"
	}

	provider := body.Provider
	if simulated {
		if provider == "" || strings.EqualFold(provider, "provider") {
			provider = "simulator"
		}
	} else if provider == "" {
		provider = "provider"
	}

	now := time.Now().UTC()
	sub := CamaraSubscription{
		ID:          uuid.NewString(),
		OwnerID:     sess.OwnerID,
		DeviceID:    body.DeviceID,
		Provider:    provider,
		EventType:   body.EventType,
		Status:      "pending",
		CallbackURL: body.CallbackURL,
		Simulated:   simulated,
		Mode:        subMode,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	// Only invoke upstream geofencing registration when a bridge URL is configured,
	// the event type is a CAMARA geofencing subscription, and explicit phone + area
	// parameters are provided. Otherwise persist honestly as "pending" without
	// fabricating coordinates or sending non-geofencing events to the geofence API.
	bridgeBase := a.camaraBridgeBaseURL()
	canRegisterUpstream := bridgeBase != "" &&
		strings.HasPrefix(body.EventType, "org.camaraproject.geofencing.") &&
		body.PhoneNumber != "" &&
		hasValidArea
	if canRegisterUpstream {
		extID, upstreamSim, regErr := a.registerUpstreamSubscription(
			r.Context(),
			bridgeBase,
			sub,
			body.PhoneNumber,
			*body.Latitude,
			*body.Longitude,
			*body.RadiusM,
		)
		if regErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"error": map[string]any{
					"code":    "upstream_registration_failed",
					"message": "failed to register subscription with CAMARA bridge",
				},
			})
			return
		}
		sub.ExternalID = extID
		sub.Status = "active"
		if upstreamSim {
			sub.Simulated = true
			sub.Mode = "simulator"
			if strings.EqualFold(sub.Provider, "provider") {
				sub.Provider = "simulator"
			}
		}
	}

	if a.DB != nil {
		if err := a.createAdminSubscriptionDB(r.Context(), sub); err != nil {
			if sub.ExternalID != "" && bridgeBase != "" {
				_ = a.deleteUpstreamSubscription(context.WithoutCancel(r.Context()), bridgeBase, sub.ExternalID)
			}
			writeError(w, err)
			return
		}
	} else {
		a.resources().PutSubscription(sub)
	}

	a.appendAudit(r.Context(), sess.OwnerID, "owner", "admin.subscription_created", "camara_subscription", sub.ID, map[string]any{
		"event_type":  sub.EventType,
		"provider":    sub.Provider,
		"simulated":   sub.Simulated,
		"status":      sub.Status,
		"external_id": sub.ExternalID,
	})
	writeJSON(w, http.StatusCreated, sub)
}

// DeleteAdminSubscription cancels any upstream registration, deletes/marks-deleted the local record,
// and appends an audit event.
func (a *API) DeleteAdminSubscription(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")

	var existing CamaraSubscription
	found := false
	if a.DB != nil {
		var getErr error
		existing, found, getErr = a.getAdminSubscriptionDB(r.Context(), sess.OwnerID, id)
		if getErr != nil {
			writeError(w, getErr)
			return
		}
	} else {
		existing, found = a.resources().GetSubscription(sess.OwnerID, id)
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "subscription not found"},
		})
		return
	}

	if existing.ExternalID != "" {
		if bridgeBase := a.camaraBridgeBaseURL(); bridgeBase != "" {
			if delErr := a.deleteUpstreamSubscription(r.Context(), bridgeBase, existing.ExternalID); delErr != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{
					"error": map[string]any{
						"code":    "upstream_cancellation_failed",
						"message": "failed to cancel subscription on CAMARA bridge",
					},
				})
				return
			}
		}
	}

	if a.DB != nil {
		deleted, err := a.deleteAdminSubscriptionDB(r.Context(), sess.OwnerID, id, time.Now().UTC())
		if err != nil {
			writeError(w, err)
			return
		}
		if !deleted {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "subscription not found"},
			})
			return
		}
	} else {
		if !a.resources().DeleteSubscription(sess.OwnerID, id) {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "subscription not found"},
			})
			return
		}
	}

	a.appendAudit(r.Context(), sess.OwnerID, "owner", "admin.subscription_deleted", "camara_subscription", id, map[string]any{
		"external_id": existing.ExternalID,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) camaraBridgeBaseURL() string {
	raw := strings.TrimSpace(a.HealthProbes.CamaraBridgeURL)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("CAMARA_BRIDGE_URL"))
	}
	if raw == "" {
		return ""
	}
	raw = strings.TrimRight(raw, "/")
	raw = strings.TrimSuffix(raw, "/healthz")
	if err := validateProbeURL(raw); err != nil {
		return ""
	}
	return raw
}

func (a *API) registerUpstreamSubscription(
	ctx context.Context,
	bridgeBase string,
	sub CamaraSubscription,
	phoneNumber string,
	latitude, longitude, radiusM float64,
) (string, bool, error) {
	reqCtx, cancel := context.WithTimeout(ctx, upstreamSubTimeout)
	defer cancel()

	payload := map[string]any{
		"event_type":   sub.EventType,
		"callback_url": sub.CallbackURL,
		"phone_number": phoneNumber,
		"latitude":     latitude,
		"longitude":    longitude,
		"radius_m":     radiusM,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", true, err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, bridgeBase+"/admin/subscriptions", bytes.NewReader(body))
	if err != nil {
		return "", true, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(os.Getenv("GEO_ADMIN_TOKEN")); tok != "" {
		req.Header.Set("X-Geo-Admin-Token", tok)
	}
	client := &http.Client{Timeout: upstreamSubTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", true, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", true, fmt.Errorf("bridge status %d", resp.StatusCode)
	}
	var out struct {
		ID         string `json:"id"`
		ExternalID string `json:"external_id"`
		Simulated  *bool  `json:"simulated"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", true, err
	}
	extID := strings.TrimSpace(out.ExternalID)
	if extID == "" {
		extID = strings.TrimSpace(out.ID)
	}
	if extID == "" {
		return "", true, fmt.Errorf("bridge returned empty external_id")
	}
	sim := true
	if out.Simulated != nil {
		sim = *out.Simulated
	}
	return extID, sim, nil
}

func (a *API) deleteUpstreamSubscription(ctx context.Context, bridgeBase, externalID string) error {
	reqCtx, cancel := context.WithTimeout(ctx, upstreamSubTimeout)
	defer cancel()

	endpoint := bridgeBase + "/admin/subscriptions/" + url.PathEscape(externalID)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	if tok := strings.TrimSpace(os.Getenv("GEO_ADMIN_TOKEN")); tok != "" {
		req.Header.Set("X-Geo-Admin-Token", tok)
	}
	client := &http.Client{Timeout: upstreamSubTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("bridge delete status %d", resp.StatusCode)
}

// AdminEvents returns recent strictly redacted CAMARA evidence events (never raw MSISDN or coordinates).
func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	a.auditAdminAccess(r)
	limit := parseClampedLimit(r.URL.Query().Get("limit"), 100, 200)

	if a.DB != nil {
		events, err := a.listAdminEventsDB(r.Context(), sess.OwnerID, limit)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": []AdminCamaraEvent{}})
}

// AdminMetrics returns real operational counts derived from backing stores (no fabricated numbers).
func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	a.auditAdminAccess(r)

	now := time.Now().UTC()
	windowStart := now.Add(-time.Hour)

	enrolledDevicesTotal := 0
	liveDevicesActive := 0
	liveWSClients := 0
	var redisIngestPointsLastHour int64

	var activeDeviceIDs []string
	if a.Store != nil {
		if devices, err := a.Store.ListDevices(r.Context(), sess.OwnerID); err == nil {
			for _, d := range devices {
				if d.Status == auth.DeviceRevoked {
					continue
				}
				enrolledDevicesTotal++
				activeDeviceIDs = append(activeDeviceIDs, d.ID)
			}
		}
	}

	if a.Redis != nil {
		if len(activeDeviceIDs) > 0 {
			keys := make([]string, len(activeDeviceIDs))
			for i, id := range activeDeviceIDs {
				keys[i] = liveKeyPrefix + id
			}
			if cnt, err := a.Redis.Exists(r.Context(), keys...).Result(); err == nil && cnt > 0 {
				liveDevicesActive = int(cnt)
			}
		}
		if raw, err := a.Redis.Get(r.Context(), redisLiveWSClientsKey).Result(); err == nil {
			if n, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && n >= 0 {
				liveWSClients = n
			}
		}
		redisIngestPointsLastHour = a.sumRedisIngestPoints(r.Context(), now)
	}

	var (
		ingestPointsPerSec    float64
		activeTripsTotal      int
		alertRatePerHour      float64
		webhookEventsAccepted int
		webhookFailures       int
	)

	if a.DB != nil {
		counts, err := a.queryAdminMetricsDB(r.Context(), sess.OwnerID, windowStart)
		if err != nil {
			writeError(w, err)
			return
		}
		ingestPointsPerSec = float64(counts.TripPointsLastHour) / 3600.0
		activeTripsTotal = counts.ActiveTrips
		alertRatePerHour = float64(counts.AlertsLastHour)
		webhookEventsAccepted = counts.WebhookAccepted
		webhookFailures = counts.WebhookRejected
	} else {
		for _, t := range a.resources().ListTrips(sess.OwnerID, "") {
			if t.Status == "recording" {
				activeTripsTotal++
			}
		}
		alertsLastHour := 0
		for _, al := range a.resources().ListAlerts(sess.OwnerID, true) {
			if !al.CreatedAt.Before(windowStart) {
				alertsLastHour++
			}
		}
		alertRatePerHour = float64(alertsLastHour)
	}
	if redisRate := float64(redisIngestPointsLastHour) / 3600.0; redisRate > ingestPointsPerSec {
		ingestPointsPerSec = redisRate
	}

	uptimeSeconds := int64(time.Since(processStartedAt).Seconds())
	if uptimeSeconds < 0 {
		uptimeSeconds = 0
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"window_start":            windowStart,
		"window_end":              now,
		"ingest_points_per_sec":   ingestPointsPerSec,
		"live_ws_clients":         liveWSClients,
		"live_devices_active":     liveDevicesActive,
		"enrolled_devices_total":  enrolledDevicesTotal,
		"active_trips_total":      activeTripsTotal,
		"alert_rate_per_hour":     alertRatePerHour,
		"webhook_events_accepted": webhookEventsAccepted,
		"webhook_failures":        webhookFailures,
		"uptime_seconds":          uptimeSeconds,
	})
}

func (a *API) sumRedisIngestPoints(ctx context.Context, now time.Time) int64 {
	if a.Redis == nil {
		return 0
	}
	curMin := now.UTC().Unix() / 60
	keys := make([]string, 60)
	for i := 0; i < 60; i++ {
		keys[i] = redisIngestPointsPrefix + strconv.FormatInt(curMin-int64(i), 10)
	}
	vals, err := a.Redis.MGet(ctx, keys...).Result()
	if err != nil {
		return 0
	}
	var total int64
	for _, v := range vals {
		if s, ok := v.(string); ok {
			if n, convErr := strconv.ParseInt(strings.TrimSpace(s), 10, 64); convErr == nil && n > 0 {
				total += n
			}
		}
	}
	return total
}

// AdminBackups reports backup artifacts discovered in GEO_BACKUP_DIR, or an honest unconfigured state.
func (a *API) AdminBackups(w http.ResponseWriter, r *http.Request) {
	a.auditAdminAccess(r)
	dir := strings.TrimSpace(os.Getenv("GEO_BACKUP_DIR"))
	if dir == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"backup_dir_configured": false,
			"retention_days":        defaultBackupRetentionDays,
			"backups":               []BackupEntry{},
		})
		return
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"backup_dir_configured": true,
			"readable":              false,
			"retention_days":        defaultBackupRetentionDays,
			"backups":               []BackupEntry{},
		})
		return
	}

	backups := make([]BackupEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !allowedBackupExts[ext] {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		backups = append(backups, BackupEntry{
			Name:       name,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UTC(),
		})
	}

	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].ModifiedAt.Equal(backups[j].ModifiedAt) {
			return backups[i].ModifiedAt.After(backups[j].ModifiedAt)
		}
		return backups[i].Name < backups[j].Name
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"backup_dir_configured": true,
		"readable":              true,
		"retention_days":        defaultBackupRetentionDays,
		"backups":               backups,
	})
}

// --- Postgres RLS helpers for Admin Ops ---

func (a *API) listAdminSubscriptionsDB(ctx context.Context, ownerID string) ([]CamaraSubscription, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, owner_id::text, device_id::text, provider, COALESCE(external_id, ''),
		       event_type, status::text, COALESCE(callback_url, ''), simulated, created_at, updated_at
		FROM camara_subscriptions
		WHERE owner_id = $1::uuid AND status != 'deleted'::camara_subscription_status
		ORDER BY created_at DESC
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]CamaraSubscription, 0)
	for rows.Next() {
		var (
			sub      CamaraSubscription
			deviceID *string
		)
		if err := rows.Scan(
			&sub.ID,
			&sub.OwnerID,
			&deviceID,
			&sub.Provider,
			&sub.ExternalID,
			&sub.EventType,
			&sub.Status,
			&sub.CallbackURL,
			&sub.Simulated,
			&sub.CreatedAt,
			&sub.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if deviceID != nil {
			sub.DeviceID = *deviceID
		}
		if sub.Simulated {
			sub.Mode = "simulator"
		} else {
			sub.Mode = "provider"
		}
		sub.CreatedAt = sub.CreatedAt.UTC()
		sub.UpdatedAt = sub.UpdatedAt.UTC()
		out = append(out, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *API) createAdminSubscriptionDB(ctx context.Context, sub CamaraSubscription) error {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, sub.OwnerID); err != nil {
		return err
	}
	var deviceParam, externalParam, callbackParam any
	if sub.DeviceID != "" {
		deviceParam = sub.DeviceID
	}
	if sub.ExternalID != "" {
		externalParam = sub.ExternalID
	}
	if sub.CallbackURL != "" {
		callbackParam = sub.CallbackURL
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO camara_subscriptions (
			id, owner_id, device_id, provider, external_id, event_type,
			status, callback_url, simulated, config, created_at, updated_at
		) VALUES (
			$1::uuid, $2::uuid, $3::uuid, $4, $5, $6,
			$7::camara_subscription_status, $8, $9, '{}'::jsonb, $10, $11
		)
	`, sub.ID, sub.OwnerID, deviceParam, sub.Provider, externalParam, sub.EventType,
		sub.Status, callbackParam, sub.Simulated, sub.CreatedAt, sub.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) getAdminSubscriptionDB(ctx context.Context, ownerID, id string) (CamaraSubscription, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return CamaraSubscription{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return CamaraSubscription{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return CamaraSubscription{}, false, err
	}
	var (
		sub      CamaraSubscription
		deviceID *string
	)
	err = tx.QueryRow(ctx, `
		SELECT id::text, owner_id::text, device_id::text, provider, COALESCE(external_id, ''),
		       event_type, status::text, COALESCE(callback_url, ''), simulated, created_at, updated_at
		FROM camara_subscriptions
		WHERE id = $1::uuid AND owner_id = $2::uuid AND status != 'deleted'::camara_subscription_status
	`, id, ownerID).Scan(
		&sub.ID, &sub.OwnerID, &deviceID, &sub.Provider, &sub.ExternalID,
		&sub.EventType, &sub.Status, &sub.CallbackURL, &sub.Simulated, &sub.CreatedAt, &sub.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CamaraSubscription{}, false, nil
		}
		return CamaraSubscription{}, false, err
	}
	if deviceID != nil {
		sub.DeviceID = *deviceID
	}
	if sub.Simulated {
		sub.Mode = "simulator"
	} else {
		sub.Mode = "provider"
	}
	if err := tx.Commit(ctx); err != nil {
		return CamaraSubscription{}, false, err
	}
	return sub, true, nil
}

func (a *API) deleteAdminSubscriptionDB(ctx context.Context, ownerID, id string, now time.Time) (bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE camara_subscriptions
		SET status = 'deleted'::camara_subscription_status, updated_at = $3
		WHERE id = $1::uuid AND owner_id = $2::uuid AND status != 'deleted'::camara_subscription_status
	`, id, ownerID, now)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (a *API) listAdminEventsDB(ctx context.Context, ownerID string, limit int) ([]AdminCamaraEvent, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}
	// Never select payload so raw coordinates or carrier metadata cannot leak.
	rows, err := tx.Query(ctx, `
		SELECT id::text, event_id, provider, event_type, device_id,
		       simulated, accepted, COALESCE(reason, ''), observed_at, created_at
		FROM camara_evidence
		WHERE owner_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2
	`, ownerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AdminCamaraEvent, 0)
	for rows.Next() {
		var ev AdminCamaraEvent
		if err := rows.Scan(
			&ev.ID,
			&ev.EventID,
			&ev.Provider,
			&ev.EventType,
			&ev.DeviceID,
			&ev.Simulated,
			&ev.Accepted,
			&ev.Reason,
			&ev.ObservedAt,
			&ev.CreatedAt,
		); err != nil {
			return nil, err
		}
		ev.DeviceID = redactDeviceRef(ev.DeviceID)
		ev.ObservedAt = ev.ObservedAt.UTC()
		ev.CreatedAt = ev.CreatedAt.UTC()
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// redactDeviceRef ensures MSISDN / phone-like strings are never emitted on admin event feeds.
func redactDeviceRef(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "unknown"
	}
	if strings.HasPrefix(s, "+") {
		return "redacted"
	}
	digits := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits++
		} else if r != '-' && r != ' ' {
			return s
		}
	}
	if digits >= 7 {
		return "redacted"
	}
	return s
}

type adminMetricCounts struct {
	TripPointsLastHour int
	ActiveTrips        int
	AlertsLastHour     int
	WebhookAccepted    int
	WebhookRejected    int
}

func (a *API) queryAdminMetricsDB(ctx context.Context, ownerID string, windowStart time.Time) (adminMetricCounts, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return adminMetricCounts{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return adminMetricCounts{}, err
	}

	var c adminMetricCounts
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM trip_points WHERE owner_id = $1::uuid AND recorded_at >= $2
	`, ownerID, windowStart).Scan(&c.TripPointsLastHour); err != nil {
		return adminMetricCounts{}, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM trips
		WHERE owner_id = $1::uuid
		  AND status = 'recording'::trip_status
		  AND COALESCE((metadata->>'paused')::boolean, false) = false
	`, ownerID).Scan(&c.ActiveTrips); err != nil {
		return adminMetricCounts{}, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM alerts WHERE owner_id = $1::uuid AND created_at >= $2
	`, ownerID, windowStart).Scan(&c.AlertsLastHour); err != nil {
		return adminMetricCounts{}, err
	}
	if err := tx.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE accepted = TRUE),
			COUNT(*) FILTER (WHERE accepted = FALSE)
		FROM camara_evidence
		WHERE owner_id = $1::uuid AND created_at >= $2
	`, ownerID, windowStart).Scan(&c.WebhookAccepted, &c.WebhookRejected); err != nil {
		return adminMetricCounts{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return adminMetricCounts{}, err
	}
	return c, nil
}

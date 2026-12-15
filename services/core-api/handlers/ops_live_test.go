package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/confidence"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/stretchr/testify/require"
)

func doJSONWithHeaders(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		buf = bytes.NewReader(b)
	} else {
		buf = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestAdminSubscriptionsCRUDAndSimulatedEnforcement(t *testing.T) {
	isolateMemoryHealthEnv(t)
	t.Setenv("CAMARA_MODE", "simulator")

	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	// Without step-up, POST/DELETE admin subscriptions must be rejected with 403 step_up_required.
	noStepPost := doJSON(t, h, http.MethodPost, "/api/v1/admin/subscriptions", map[string]any{
		"event_type": "org.camaraproject.geofencing.v0.area-entered",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, noStepPost.Code)
	require.Contains(t, noStepPost.Body.String(), "step_up_required")

	elevateStepUp(t, h, boot)

	// Initially empty list.
	listEmpty := doJSON(t, h, http.MethodGet, "/api/v1/admin/subscriptions", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, listEmpty.Code)
	var listResp struct {
		Subscriptions []handlers.CamaraSubscription `json:"subscriptions"`
	}
	require.NoError(t, json.Unmarshal(listEmpty.Body.Bytes(), &listResp))
	require.Empty(t, listResp.Subscriptions)

	// Create subscription attempting simulated: false in simulator mode — MUST force simulated: true!
	createBody := map[string]any{
		"event_type":   "org.camaraproject.geofencing.v0.area-entered",
		"callback_url": "https://bridge.internal.example/webhooks/camara",
		"provider":     "provider",
		"simulated":    false,
	}
	idemHeaders := map[string]string{"Idempotency-Key": "sub-create-key-1"}
	createRR := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/admin/subscriptions", createBody, []*http.Cookie{boot.Cookie}, idemHeaders)
	require.Equal(t, http.StatusCreated, createRR.Code, "body: %s", createRR.Body.String())

	var created handlers.CamaraSubscription
	require.NoError(t, json.Unmarshal(createRR.Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)
	require.Equal(t, boot.OwnerID, created.OwnerID)
	require.Equal(t, "org.camaraproject.geofencing.v0.area-entered", created.EventType)
	require.True(t, created.Simulated, "CAMARA_MODE!=provider must force simulated=true")
	require.Equal(t, "simulator", created.Mode)
	require.Equal(t, "simulator", created.Provider)
	require.Equal(t, "pending", created.Status, "without an upstream bridge configured, subscription must stay pending rather than claiming active")
	require.Empty(t, created.ExternalID)

	// Replay with same Idempotency-Key returns identical subscription and does not create a second one.
	replayRR := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/admin/subscriptions", createBody, []*http.Cookie{boot.Cookie}, idemHeaders)
	require.Equal(t, http.StatusCreated, replayRR.Code)
	require.Equal(t, "true", replayRR.Header().Get("X-Idempotency-Replayed"))
	var replayed handlers.CamaraSubscription
	require.NoError(t, json.Unmarshal(replayRR.Body.Bytes(), &replayed))
	require.Equal(t, created.ID, replayed.ID)

	// List returns exactly 1 subscription.
	listOne := doJSON(t, h, http.MethodGet, "/api/v1/admin/subscriptions", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, listOne.Code)
	require.NoError(t, json.Unmarshal(listOne.Body.Bytes(), &listResp))
	require.Len(t, listResp.Subscriptions, 1)
	require.Equal(t, created.ID, listResp.Subscriptions[0].ID)

	// Delete subscription -> 204.
	delRR := doJSON(t, h, http.MethodDelete, "/api/v1/admin/subscriptions/"+created.ID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNoContent, delRR.Code)

	// Second delete -> 404.
	delAgain := doJSON(t, h, http.MethodDelete, "/api/v1/admin/subscriptions/"+created.ID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNotFound, delAgain.Code)

	// Now wire an upstream CAMARA bridge and verify:
	// 1. Non-geofencing or missing phone/area stays "pending" without hitting the bridge.
	// 2. Geofencing with explicit phone_number + area registers upstream -> "active" + external_id + upstream DELETE.
	var (
		upstreamCreated int
		upstreamDeleted string
		gotPhone        string
		gotRadius       float64
	)
	bridgeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/admin/subscriptions":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			gotPhone, _ = req["phone_number"].(string)
			gotRadius, _ = req["radius_m"].(float64)
			upstreamCreated++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"sim-ext-77","external_id":"sim-ext-77","status":"active","mode":"simulator","simulated":true}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/admin/subscriptions/sim-ext-77":
			upstreamDeleted = "sim-ext-77"
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer bridgeSrv.Close()
	api.HealthProbes.CamaraBridgeURL = bridgeSrv.URL + "/healthz"

	// Non-geofencing event stays pending and does not call the geofencing bridge.
	simSwapCreate := doJSON(t, h, http.MethodPost, "/api/v1/admin/subscriptions", map[string]any{
		"event_type": "org.camaraproject.sim-swap.v0.swapped",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, simSwapCreate.Code)
	var simSwapSub handlers.CamaraSubscription
	require.NoError(t, json.Unmarshal(simSwapCreate.Body.Bytes(), &simSwapSub))
	require.Equal(t, "pending", simSwapSub.Status)
	require.Equal(t, 0, upstreamCreated)

	// Geofencing with explicit phone + area registers upstream and becomes active.
	liveBody := map[string]any{
		"event_type":   "org.camaraproject.geofencing.v0.area-entered",
		"callback_url": "https://bridge.internal.example/webhooks/camara",
		"phone_number": "+8801700000001",
		"latitude":     23.8103,
		"longitude":    90.4125,
		"radius_m":     350.0,
	}
	liveCreate := doJSON(t, h, http.MethodPost, "/api/v1/admin/subscriptions", liveBody, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, liveCreate.Code, "body: %s", liveCreate.Body.String())
	var liveSub handlers.CamaraSubscription
	require.NoError(t, json.Unmarshal(liveCreate.Body.Bytes(), &liveSub))
	require.Equal(t, "active", liveSub.Status)
	require.Equal(t, "sim-ext-77", liveSub.ExternalID)
	require.True(t, liveSub.Simulated)
	require.Equal(t, 1, upstreamCreated)
	require.Equal(t, "+8801700000001", gotPhone)
	require.Equal(t, 350.0, gotRadius)

	liveDel := doJSON(t, h, http.MethodDelete, "/api/v1/admin/subscriptions/"+liveSub.ID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNoContent, liveDel.Code)
	require.Equal(t, "sim-ext-77", upstreamDeleted)

	// Verify audit trail recorded admin.subscription_created and admin.subscription_deleted.
	events, valid, err := api.Store.ListAuditEvents(context.Background(), boot.OwnerID, 50)
	require.NoError(t, err)
	require.True(t, valid)
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.Action] = true
	}
	require.True(t, seen["admin.subscription_created"])
	require.True(t, seen["admin.subscription_deleted"])
}

func TestAdminCarriersDerivesUpstreamStatusFromProbe(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	defer bridgeSrv.Close()
	simSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulated"}`, nil)

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: simSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}
	api.HealthCacheTTL = 40 * time.Millisecond
	api.HealthProbeTimeout = 300 * time.Millisecond

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	rr1 := doJSON(t, h, http.MethodGet, "/api/v1/admin/carriers", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr1.Code)
	var body1 map[string]any
	require.NoError(t, json.Unmarshal(rr1.Body.Bytes(), &body1))
	require.Equal(t, "simulator", body1["mode"])
	require.Equal(t, "ok", body1["upstream_status"])
	require.Equal(t, true, body1["simulated"])
	require.NotEmpty(t, body1["checked_at"])
	require.Contains(t, body1["label_policy"], "Simulated vs Provider")

	// Stop simulator upstream and wait past cache TTL -> upstream_status flips to "down".
	simSrv.Close()
	time.Sleep(60 * time.Millisecond)

	rr2 := doJSON(t, h, http.MethodGet, "/api/v1/admin/carriers", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr2.Code)
	var body2 map[string]any
	require.NoError(t, json.Unmarshal(rr2.Body.Bytes(), &body2))
	require.Equal(t, "down", body2["upstream_status"])
	require.Equal(t, true, body2["simulated"])
}

func TestAdminMetricsRealDeviceTripAndAlertCounts(t *testing.T) {
	isolateMemoryHealthEnv(t)

	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	// Enroll 2 devices (leave 1 active, revoke 1 -> enrolled_devices_total == 1).
	enroll1 := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label": "Pixel", "platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll1.Code)
	var d1 struct {
		DeviceID string `json:"device_id"`
	}
	require.NoError(t, json.Unmarshal(enroll1.Body.Bytes(), &d1))

	enroll2 := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label": "OldPhone", "platform": "ios",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll2.Code)
	var d2 struct {
		DeviceID string `json:"device_id"`
	}
	require.NoError(t, json.Unmarshal(enroll2.Body.Bytes(), &d2))
	rev := doJSON(t, h, http.MethodPost, "/api/v1/devices/"+d2.DeviceID+"/revoke", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rev.Code)

	// Grant trip_recording consent and create 1 recording trip.
	grantRec := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "trip_recording", "granted": true, "version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grantRec.Code)
	tripRR := doJSON(t, h, http.MethodPost, "/api/v1/trips", map[string]any{
		"device_id": d1.DeviceID,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, tripRR.Code)

	// Seed 2 recent alerts (within last 60m) and 1 old alert (2h ago).
	now := time.Now().UTC()
	api.Resources.SeedAlert(handlers.Alert{
		ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1", OwnerID: boot.OwnerID,
		Kind: "geofence_enter", Severity: "info", Title: "A1", Body: "B1", CreatedAt: now.Add(-10 * time.Minute),
	})
	api.Resources.SeedAlert(handlers.Alert{
		ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2", OwnerID: boot.OwnerID,
		Kind: "geofence_exit", Severity: "info", Title: "A2", Body: "B2", CreatedAt: now.Add(-5 * time.Minute),
	})
	api.Resources.SeedAlert(handlers.Alert{
		ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa3", OwnerID: boot.OwnerID,
		Kind: "system", Severity: "info", Title: "Old", Body: "Old", CreatedAt: now.Add(-2 * time.Hour),
	})

	rr := doJSON(t, h, http.MethodGet, "/api/v1/admin/metrics", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr.Code)

	var m map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &m))
	require.Equal(t, float64(1), m["enrolled_devices_total"])
	require.Equal(t, float64(1), m["active_trips_total"])
	require.Equal(t, float64(2), m["alert_rate_per_hour"])
	require.Equal(t, float64(0), m["live_devices_active"])
	require.Equal(t, float64(0), m["live_ws_clients"])
	require.Equal(t, float64(0), m["webhook_events_accepted"])
	require.Equal(t, float64(0), m["webhook_failures"])
	require.GreaterOrEqual(t, m["uptime_seconds"].(float64), float64(0))
	require.NotEmpty(t, m["window_start"])
	require.NotEmpty(t, m["window_end"])

	// Also verify AdminEvents returns empty slice honestly in no-DB mode.
	evRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/events", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, evRR.Code)
	var evBody struct {
		Events []handlers.AdminCamaraEvent `json:"events"`
	}
	require.NoError(t, json.Unmarshal(evRR.Body.Bytes(), &evBody))
	require.Empty(t, evBody.Events)
}

func TestAdminBackupsHonestUnsetAndTempDirScan(t *testing.T) {
	isolateMemoryHealthEnv(t)

	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	// Case 1: GEO_BACKUP_DIR unset -> honest empty response.
	t.Setenv("GEO_BACKUP_DIR", "")
	rrUnset := doJSON(t, h, http.MethodGet, "/api/v1/admin/backups", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rrUnset.Code)
	var unsetBody struct {
		Configured    bool                   `json:"backup_dir_configured"`
		RetentionDays int                    `json:"retention_days"`
		Backups       []handlers.BackupEntry `json:"backups"`
	}
	require.NoError(t, json.Unmarshal(rrUnset.Body.Bytes(), &unsetBody))
	require.False(t, unsetBody.Configured)
	require.Equal(t, 7, unsetBody.RetentionDays)
	require.Empty(t, unsetBody.Backups)

	// Case 2: GEO_BACKUP_DIR set to temp dir with mixed files -> lists only allowed non-hidden backup files newest-first.
	dir := t.TempDir()
	olderPath := filepath.Join(dir, "geo_20261214.sql.gz")
	midPath := filepath.Join(dir, "geo_20261215.enc")
	newestAgePath := filepath.Join(dir, "geo_20261215.dump.age")
	hiddenPath := filepath.Join(dir, ".hidden.sql")
	ignoredPath := filepath.Join(dir, "notes.txt")
	subDir := filepath.Join(dir, "nested.bak")

	require.NoError(t, os.WriteFile(olderPath, []byte("older-backup"), 0o600))
	require.NoError(t, os.WriteFile(midPath, []byte("newer-backup-bytes"), 0o600))
	require.NoError(t, os.WriteFile(newestAgePath, []byte("age-encrypted-dump"), 0o600))
	require.NoError(t, os.WriteFile(hiddenPath, []byte("secret"), 0o600))
	require.NoError(t, os.WriteFile(ignoredPath, []byte("ignore"), 0o600))
	require.NoError(t, os.Mkdir(subDir, 0o700))

	tOld := time.Now().UTC().Add(-2 * time.Hour)
	tMid := time.Now().UTC().Add(-15 * time.Minute)
	tNew := time.Now().UTC().Add(-2 * time.Minute)
	require.NoError(t, os.Chtimes(olderPath, tOld, tOld))
	require.NoError(t, os.Chtimes(midPath, tMid, tMid))
	require.NoError(t, os.Chtimes(newestAgePath, tNew, tNew))

	t.Setenv("GEO_BACKUP_DIR", dir)
	rrSet := doJSON(t, h, http.MethodGet, "/api/v1/admin/backups", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rrSet.Code)
	require.NotContains(t, rrSet.Body.String(), dir, "must never leak filesystem path")

	var setBody struct {
		Configured    bool                   `json:"backup_dir_configured"`
		RetentionDays int                    `json:"retention_days"`
		Backups       []handlers.BackupEntry `json:"backups"`
	}
	require.NoError(t, json.Unmarshal(rrSet.Body.Bytes(), &setBody))
	require.True(t, setBody.Configured)
	require.Equal(t, 7, setBody.RetentionDays)
	require.Len(t, setBody.Backups, 3)
	require.Equal(t, "geo_20261215.dump.age", setBody.Backups[0].Name)
	require.Equal(t, int64(len("age-encrypted-dump")), setBody.Backups[0].SizeBytes)
	require.Equal(t, "geo_20261215.enc", setBody.Backups[1].Name)
	require.Equal(t, int64(len("newer-backup-bytes")), setBody.Backups[1].SizeBytes)
	require.Equal(t, "geo_20261214.sql.gz", setBody.Backups[2].Name)
	require.Equal(t, int64(len("older-backup")), setBody.Backups[2].SizeBytes)
}

func TestGeofenceCreateIdempotencyReplayCreatesOnlyOne(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	payload := map[string]any{
		"name":     "Office",
		"center":   map[string]any{"latitude": 23.8103, "longitude": 90.4125},
		"radius_m": 200.0,
		"triggers": []string{"enter", "exit"},
		"enabled":  true,
	}
	hdrs := map[string]string{"Idempotency-Key": "geofence-idem-key-1"}

	rr1 := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/geofences", payload, []*http.Cookie{boot.Cookie}, hdrs)
	require.Equal(t, http.StatusCreated, rr1.Code)
	require.Empty(t, rr1.Header().Get("X-Idempotency-Replayed"))
	var g1 handlers.Geofence
	require.NoError(t, json.Unmarshal(rr1.Body.Bytes(), &g1))

	// Replay with identical payload -> identical geofence ID + X-Idempotency-Replayed: true.
	rr2 := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/geofences", payload, []*http.Cookie{boot.Cookie}, hdrs)
	require.Equal(t, http.StatusCreated, rr2.Code)
	require.Equal(t, "true", rr2.Header().Get("X-Idempotency-Replayed"))
	var g2 handlers.Geofence
	require.NoError(t, json.Unmarshal(rr2.Body.Bytes(), &g2))
	require.Equal(t, g1.ID, g2.ID)

	// Reusing key with different payload -> 409 idempotency_conflict.
	differentPayload := map[string]any{
		"name":     "Different Office",
		"center":   map[string]any{"latitude": 23.8103, "longitude": 90.4125},
		"radius_m": 250.0,
	}
	rrConflict := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/geofences", differentPayload, []*http.Cookie{boot.Cookie}, hdrs)
	require.Equal(t, http.StatusConflict, rrConflict.Code)
	require.Contains(t, rrConflict.Body.String(), "idempotency_conflict")

	// List geofences confirms only 1 geofence was created!
	listRR := doJSON(t, h, http.MethodGet, "/api/v1/geofences", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, listRR.Code)
	var listBody struct {
		Geofences []handlers.Geofence `json:"geofences"`
	}
	require.NoError(t, json.Unmarshal(listRR.Body.Bytes(), &listBody))
	require.Len(t, listBody.Geofences, 1)
	require.Equal(t, g1.ID, listBody.Geofences[0].ID)
}

func TestTripsConsentIdempotencyLifecycleAndPointsNoStore(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label": "Tracker", "platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll.Code)
	var dev struct {
		DeviceID string `json:"device_id"`
	}
	require.NoError(t, json.Unmarshal(enroll.Body.Bytes(), &dev))

	// Without trip_recording consent -> 403 consent_denied.
	denied := doJSON(t, h, http.MethodPost, "/api/v1/trips", map[string]string{"device_id": dev.DeviceID}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, denied.Code)
	require.Contains(t, denied.Body.String(), "consent_denied")

	// Grant trip_recording consent.
	grant := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "trip_recording", "granted": true, "version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grant.Code)

	// Create trip with Idempotency-Key + replay.
	hdrs := map[string]string{"Idempotency-Key": "trip-create-idem-1"}
	c1 := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/trips", map[string]string{"device_id": dev.DeviceID}, []*http.Cookie{boot.Cookie}, hdrs)
	require.Equal(t, http.StatusCreated, c1.Code)
	var t1 handlers.Trip
	require.NoError(t, json.Unmarshal(c1.Body.Bytes(), &t1))

	c2 := doJSONWithHeaders(t, h, http.MethodPost, "/api/v1/trips", map[string]string{"device_id": dev.DeviceID}, []*http.Cookie{boot.Cookie}, hdrs)
	require.Equal(t, http.StatusCreated, c2.Code)
	require.Equal(t, "true", c2.Header().Get("X-Idempotency-Replayed"))
	var t2 handlers.Trip
	require.NoError(t, json.Unmarshal(c2.Body.Bytes(), &t2))
	require.Equal(t, t1.ID, t2.ID)

	// Pause and stop trip.
	pauseRR := doJSON(t, h, http.MethodPatch, "/api/v1/trips/"+t1.ID, map[string]string{"status": "paused"}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, pauseRR.Code)
	var paused handlers.Trip
	require.NoError(t, json.Unmarshal(pauseRR.Body.Bytes(), &paused))
	require.Equal(t, "paused", paused.Status)

	stopRR := doJSON(t, h, http.MethodPatch, "/api/v1/trips/"+t1.ID, map[string]string{"status": "stopped"}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, stopRR.Code)
	var stopped handlers.Trip
	require.NoError(t, json.Unmarshal(stopRR.Body.Bytes(), &stopped))
	require.Equal(t, "stopped", stopped.Status)
	require.NotNil(t, stopped.EndedAt)

	// TripPoints returns Cache-Control: no-store.
	ptsRR := doJSON(t, h, http.MethodGet, "/api/v1/trips/"+t1.ID+"/points", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, ptsRR.Code)
	require.Equal(t, "no-store", ptsRR.Header().Get("Cache-Control"))

	// Delete trip -> 204, then Get -> 404.
	delRR := doJSON(t, h, http.MethodDelete, "/api/v1/trips/"+t1.ID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNoContent, delRR.Code)
	getAfter := doJSON(t, h, http.MethodGet, "/api/v1/trips/"+t1.ID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNotFound, getAfter.Code)
}

func TestApplyCamaraEvidenceSimulatedVsProviderLabeling(t *testing.T) {
	now := time.Now().UTC()
	acc := 12.0
	mocked := false
	devID := "22222222-2222-2222-2222-222222222222"

	t.Run("simulated_evidence_always_labeled_Simulated", func(t *testing.T) {
		in := confidence.AssessInput{
			DeviceID:   devID,
			CamaraMode: "provider",
			Input: confidence.Input{
				AccuracyM:  &acc,
				ObservedAt: &now,
				ReceivedAt: &now,
				Mocked:     &mocked,
			},
		}
		rows := []handlers.CamaraEvidenceRecord{
			{
				DeviceID:   devID,
				Provider:   "simulator",
				EventType:  "location_verification",
				Simulated:  true,
				Payload:    map[string]any{"attributes": map[string]any{"verificationResult": "TRUE"}},
				ObservedAt: now,
			},
		}
		handlers.ApplyCamaraEvidence(&in, rows, devID, 1, "provider")
		require.NotNil(t, in.NetworkAgreement)
		require.True(t, *in.NetworkAgreement)
		require.Equal(t, "simulator", in.CamaraMode)

		assessment := confidence.Assess(in, now)
		var camaraSig *confidence.Signal
		for i := range assessment.Signals {
			if assessment.Signals[i].Source == "camara" {
				camaraSig = &assessment.Signals[i]
				break
			}
		}
		require.NotNil(t, camaraSig)
		require.Equal(t, "simulator", camaraSig.Mode)
		require.Equal(t, "Simulated", camaraSig.Label)
	})

	t.Run("provider_evidence_labeled_Provider_only_when_provider_mode_and_not_simulated", func(t *testing.T) {
		in := confidence.AssessInput{
			DeviceID: devID,
			Input: confidence.Input{
				AccuracyM:  &acc,
				ObservedAt: &now,
				ReceivedAt: &now,
				Mocked:     &mocked,
			},
		}
		rows := []handlers.CamaraEvidenceRecord{
			{
				DeviceID:   devID,
				Provider:   "carrier-prod",
				EventType:  "location_verification",
				Simulated:  false,
				Payload:    map[string]any{"verificationResult": "TRUE"},
				ObservedAt: now,
			},
			{
				DeviceID:   devID,
				Provider:   "carrier-prod",
				EventType:  "sim_swap",
				Simulated:  false,
				Payload:    map[string]any{"swapped": false},
				ObservedAt: now,
			},
		}
		handlers.ApplyCamaraEvidence(&in, rows, devID, 1, "provider")
		require.NotNil(t, in.NetworkAgreement)
		require.True(t, *in.NetworkAgreement)
		require.NotNil(t, in.RecentSIMSwap)
		require.False(t, *in.RecentSIMSwap)
		require.Equal(t, "provider", in.CamaraMode)

		assessment := confidence.Assess(in, now)
		var camaraSig *confidence.Signal
		for i := range assessment.Signals {
			if assessment.Signals[i].Source == "camara" {
				camaraSig = &assessment.Signals[i]
				break
			}
		}
		require.NotNil(t, camaraSig)
		require.Equal(t, "provider", camaraSig.Mode)
		require.Equal(t, "Provider", camaraSig.Label)
		require.Equal(t, "high", assessment.Confidence)
	})

	t.Run("missing_evidence_stays_advisory_non_accusatory", func(t *testing.T) {
		in := confidence.AssessInput{
			DeviceID: devID,
			Input: confidence.Input{
				AccuracyM:  &acc,
				ObservedAt: &now,
				ReceivedAt: &now,
				Mocked:     &mocked,
			},
		}
		handlers.ApplyCamaraEvidence(&in, nil, devID, 1, "simulator")
		assessment := confidence.Assess(in, now)
		require.Contains(t, assessment.Caveats, "Carrier verification unavailable; coverage reduced only")
		for _, c := range assessment.Caveats {
			require.NotContains(t, c, "spoof")
		}
	})

	t.Run("unmapped_non_uuid_evidence_never_attaches_even_with_one_live_device", func(t *testing.T) {
		in := confidence.AssessInput{
			DeviceID: devID,
			Input: confidence.Input{
				AccuracyM:  &acc,
				ObservedAt: &now,
				ReceivedAt: &now,
				Mocked:     &mocked,
			},
		}
		rows := []handlers.CamaraEvidenceRecord{
			{
				DeviceID:   "device:evt-991",
				Provider:   "simulator",
				EventType:  "location_verification",
				Simulated:  true,
				Payload:    map[string]any{"verificationResult": "TRUE"},
				ObservedAt: now,
			},
		}
		handlers.ApplyCamaraEvidence(&in, rows, devID, 1, "simulator")
		require.Nil(t, in.NetworkAgreement)
		require.Nil(t, in.RecentSIMSwap)
	})

	t.Run("unknown_verification_result_and_generic_camara_event_leave_agreement_unset", func(t *testing.T) {
		for _, ev := range []handlers.CamaraEvidenceRecord{
			{
				DeviceID:   devID,
				Provider:   "simulator",
				EventType:  "geofence_enter",
				Simulated:  true,
				Payload:    map[string]any{"verificationResult": "UNKNOWN"},
				ObservedAt: now,
			},
			{
				DeviceID:   devID,
				Provider:   "simulator",
				EventType:  "camara_event",
				Simulated:  true,
				Payload:    map[string]any{"attributes": map[string]any{"ce_type": "org.camaraproject.sim-swap.v0.swapped", "source": "sim"}},
				ObservedAt: now,
			},
		} {
			in := confidence.AssessInput{
				DeviceID: devID,
				Input: confidence.Input{
					AccuracyM:  &acc,
					ObservedAt: &now,
					ReceivedAt: &now,
					Mocked:     &mocked,
				},
			}
			handlers.ApplyCamaraEvidence(&in, []handlers.CamaraEvidenceRecord{ev}, devID, 1, "simulator")
			require.Nil(t, in.NetworkAgreement, "event %s must not fabricate network agreement", ev.EventType)
		}
	})
}

var _ = auth.DeviceActive

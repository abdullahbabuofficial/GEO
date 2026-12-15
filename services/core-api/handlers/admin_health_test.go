package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/stretchr/testify/require"
)

func elevateStepUp(t *testing.T, h http.Handler, boot bootstrapResult) {
	t.Helper()

	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{
		"step_up": true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, optsRR.Code, "step-up options body: %s", optsRR.Body.String())

	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))
	require.True(t, opts.StepUp)

	assertion, err := boot.Authenticator.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)

	verifyRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, verifyRR.Code, "step-up verify body: %s", verifyRR.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(verifyRR.Body.Bytes(), &body))
	require.Equal(t, true, body["stepUp"])
}

func isolateMemoryHealthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "")
	t.Setenv("REDIS_URL", "")
	t.Setenv("CAMARA_MODE", "simulator")
	t.Setenv("INGEST_GATEWAY_HEALTH_URL", "")
	t.Setenv("CAMARA_BRIDGE_HEALTH_URL", "")
	t.Setenv("CAMARA_UPSTREAM_HEALTH_URL", "")
}

func newFakeHealthServer(t *testing.T, status int, payload string, hits *atomic.Int64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	}))
}

func componentByName(t *testing.T, comps []handlers.AdminHealthComponent) map[string]handlers.AdminHealthComponent {
	t.Helper()
	out := make(map[string]handlers.AdminHealthComponent, len(comps))
	for _, c := range comps {
		out[c.Name] = c
	}
	return out
}

func TestAdminHealthAllUpstreamsHealthy(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true,"service":"ingest-gateway"}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulator"}`, nil)
	defer bridgeSrv.Close()
	simSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulated"}`, nil)
	defer simSrv.Close()

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: simSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}
	api.HealthCacheTTL = 100 * time.Millisecond

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr.Code, "body: %s", rr.Body.String())

	var snap handlers.HealthSnapshot
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &snap))
	require.Equal(t, "ok", snap.Status)

	parsedTop, err := time.Parse(time.RFC3339, snap.CheckedAt)
	require.NoError(t, err, "top-level checked_at must be valid RFC3339")
	require.Equal(t, time.UTC, parsedTop.Location())

	// Inspect raw JSON too so we verify latency_ms is always present even when 0.
	var raw struct {
		Components []map[string]any `json:"components"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &raw))
	require.Len(t, raw.Components, 6)
	for _, rc := range raw.Components {
		lat, exists := rc["latency_ms"]
		require.True(t, exists, "latency_ms missing on component %v", rc["name"])
		require.GreaterOrEqual(t, lat.(float64), float64(0))
	}

	byName := componentByName(t, snap.Components)
	for _, name := range []string{"core-api", "ingest-gateway", "camara-bridge", "postgres", "redis", "camara-upstream"} {
		comp, ok := byName[name]
		require.True(t, ok, "missing component %s", name)
		require.Equal(t, "ok", comp.Status, "component %s unexpected status (detail=%q)", name, comp.Detail)
		require.GreaterOrEqual(t, comp.LatencyMs, int64(0))
		_, err := time.Parse(time.RFC3339, comp.CheckedAt)
		require.NoError(t, err, "component %s checked_at must be valid RFC3339", name)
		// Never leak probe URLs or loopback addresses into detail strings.
		require.NotContains(t, comp.Detail, "http://")
		require.NotContains(t, comp.Detail, "127.0.0.1")
	}

	require.True(t, byName["camara-upstream"].Simulated, "camara-upstream must set simulated=true in simulator mode")
	require.False(t, byName["ingest-gateway"].Simulated)
	require.False(t, byName["camara-bridge"].Simulated)
}

func TestAdminHealthCacheExpiryAndDownFlip(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	simSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulated"}`, nil)
	defer simSrv.Close()

	cacheTTL := 50 * time.Millisecond
	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: simSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}
	api.HealthCacheTTL = cacheTTL
	api.HealthProbeTimeout = 300 * time.Millisecond

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	// Initial call populates cache with all healthy.
	rr1 := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr1.Code)
	var snap1 handlers.HealthSnapshot
	require.NoError(t, json.Unmarshal(rr1.Body.Bytes(), &snap1))
	require.Equal(t, "ok", snap1.Status)
	require.Equal(t, "ok", componentByName(t, snap1.Components)["camara-bridge"].Status)

	// Stop camara-bridge fake server and wait just past one cache TTL window.
	bridgeSrv.Close()
	time.Sleep(cacheTTL + 30*time.Millisecond)

	rr2 := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr2.Code, "HTTP status must remain 200 when a dependency is down")

	var snap2 handlers.HealthSnapshot
	require.NoError(t, json.Unmarshal(rr2.Body.Bytes(), &snap2))
	require.Equal(t, "degraded", snap2.Status)

	comps2 := componentByName(t, snap2.Components)
	require.Equal(t, "down", comps2["camara-bridge"].Status)
	require.Equal(t, "ok", comps2["ingest-gateway"].Status)
	require.Equal(t, "ok", comps2["camara-upstream"].Status)
	require.True(t, comps2["camara-upstream"].Simulated)
	require.NotContains(t, comps2["camara-bridge"].Detail, "127.0.0.1")
}

func TestAdminHealthSlowUpstreamRespectsTimeoutBudget(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	defer bridgeSrv.Close()

	stopSlow := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		case <-stopSlow:
		}
	}))
	defer func() {
		close(stopSlow)
		slowSrv.Close()
	}()

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: slowSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}
	api.HealthProbeTimeout = 150 * time.Millisecond
	api.HealthCacheTTL = 50 * time.Millisecond

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	start := time.Now()
	rr := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	elapsed := time.Since(start)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Less(t, elapsed, time.Second, "endpoint must return within timeout budget, took %s", elapsed)

	var snap handlers.HealthSnapshot
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &snap))
	require.Equal(t, "degraded", snap.Status)

	comps := componentByName(t, snap.Components)
	require.Equal(t, "down", comps["camara-upstream"].Status)
	require.True(t, comps["camara-upstream"].Simulated)
	require.Contains(t, strings.ToLower(comps["camara-upstream"].Detail), "timeout")
	require.Equal(t, "ok", comps["ingest-gateway"].Status)
	require.Equal(t, "ok", comps["camara-bridge"].Status)
}

func TestAdminHealthRequiresStepUp(t *testing.T) {
	isolateMemoryHealthEnv(t)

	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	// Unauthenticated -> 401.
	unauthRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauthRR.Code)

	// Authenticated without step-up -> 403 step_up_required.
	noStepUpRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, noStepUpRR.Code)
	require.Contains(t, noStepUpRR.Body.String(), "step_up_required")
}

func TestAdminHealthCoalescesConcurrentRequests(t *testing.T) {
	isolateMemoryHealthEnv(t)

	var ingestHits atomic.Int64
	ingestSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ingestHits.Add(1)
		time.Sleep(40 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer ingestSrv.Close()

	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	defer bridgeSrv.Close()
	simSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulated"}`, nil)
	defer simSrv.Close()

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: simSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}
	api.HealthCacheTTL = 5 * time.Second

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	const callers = 8
	var wg sync.WaitGroup
	wg.Add(callers)
	statuses := make([]int, callers)
	for i := 0; i < callers; i++ {
		i := i
		go func() {
			defer wg.Done()
			rr := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
			statuses[i] = rr.Code
		}()
	}
	wg.Wait()

	for i, code := range statuses {
		require.Equal(t, http.StatusOK, code, "caller %d failed", i)
	}
	require.Equal(t, int64(1), ingestHits.Load(), "concurrent calls must coalesce to a single upstream probe")
}

func TestAdminHealthRejectsCredentialedProbeURL(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	defer bridgeSrv.Close()

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: "https://carrier-user:super-secret-token@example.invalid/healthz",
		CamaraMode:        "provider",
	}

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr.Code)
	require.NotContains(t, rr.Body.String(), "super-secret-token")
	require.NotContains(t, rr.Body.String(), "carrier-user")

	var snap handlers.HealthSnapshot
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &snap))
	require.Equal(t, "degraded", snap.Status)
	upstream := componentByName(t, snap.Components)["camara-upstream"]
	require.Equal(t, "down", upstream.Status)
	require.False(t, upstream.Simulated)
	require.Equal(t, "invalid probe url", upstream.Detail)
}

func TestStepUpClearRevokesAdminElevationOnly(t *testing.T) {
	isolateMemoryHealthEnv(t)

	ingestSrv := newFakeHealthServer(t, http.StatusOK, `{"ok":true}`, nil)
	defer ingestSrv.Close()
	bridgeSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok"}`, nil)
	defer bridgeSrv.Close()
	simSrv := newFakeHealthServer(t, http.StatusOK, `{"status":"ok","mode":"simulated"}`, nil)
	defer simSrv.Close()

	api, _, h := testAPI(t)
	api.HealthProbes = handlers.HealthProbeConfig{
		IngestGatewayURL:  ingestSrv.URL + "/healthz",
		CamaraBridgeURL:   bridgeSrv.URL + "/healthz",
		CamaraUpstreamURL: simSrv.URL + "/healthz",
		CamaraMode:        "simulator",
	}

	// Unauthenticated POST /api/v1/auth/step-up/clear -> 401.
	unauthClear := doJSON(t, h, http.MethodPost, "/api/v1/auth/step-up/clear", nil, nil)
	require.Equal(t, http.StatusUnauthorized, unauthClear.Code)

	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	// Confirm /auth/me reports step_up_active: true and admin/health succeeds.
	meBefore := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, meBefore.Code)
	var meBeforeBody map[string]any
	require.NoError(t, json.Unmarshal(meBefore.Body.Bytes(), &meBeforeBody))
	require.Equal(t, true, meBeforeBody["authenticated"])
	require.Equal(t, true, meBeforeBody["step_up_active"])
	require.NotEmpty(t, meBeforeBody["step_up_expires_at"])

	adminBefore := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, adminBefore.Code)

	// Clear step-up on the active session.
	clearRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/step-up/clear", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, clearRR.Code, "clear body: %s", clearRR.Body.String())
	var clearBody map[string]any
	require.NoError(t, json.Unmarshal(clearRR.Body.Bytes(), &clearBody))
	require.Equal(t, true, clearBody["ok"])
	require.Equal(t, false, clearBody["step_up_active"])

	// /auth/me now reports step_up_active: false while keeping owner authenticated.
	meAfter := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, meAfter.Code)
	var meAfterBody map[string]any
	require.NoError(t, json.Unmarshal(meAfter.Body.Bytes(), &meAfterBody))
	require.Equal(t, true, meAfterBody["authenticated"])
	require.Equal(t, boot.OwnerID, meAfterBody["owner_id"])
	require.Equal(t, false, meAfterBody["step_up_active"])
	_, hasExp := meAfterBody["step_up_expires_at"]
	require.False(t, hasExp, "step_up_expires_at should be omitted once cleared")

	// Subsequent admin/health is blocked with 403 step_up_required.
	adminAfter := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, adminAfter.Code)
	require.Contains(t, adminAfter.Body.String(), "step_up_required")

	// Regular owner-authenticated endpoints remain accessible.
	devicesRR := doJSON(t, h, http.MethodGet, "/api/v1/devices", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, devicesRR.Code)

	// Audit chain records auth.step_up_cleared and remains verified.
	events, valid, err := api.Store.ListAuditEvents(context.Background(), boot.OwnerID, 50)
	require.NoError(t, err)
	require.True(t, valid)
	foundCleared := false
	for _, ev := range events {
		if ev.Action == "auth.step_up_cleared" && ev.ResourceType == "session" && ev.ResourceID == boot.SessionID {
			foundCleared = true
			break
		}
	}
	require.True(t, foundCleared, "expected auth.step_up_cleared audit event")
}

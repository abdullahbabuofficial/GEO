package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

const (
	testBootstrapToken = "bootstrap-secret-test-12345"
	testRPID           = "localhost"
	testOrigin         = "http://localhost:5173"
)

func testAPI(t *testing.T) (*handlers.API, *auth.Service, http.Handler) {
	t.Helper()
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")

	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: testBootstrapToken,
		RPID:           testRPID,
		RPOrigins:      []string{testOrigin},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: store}
	return api, svc, handlers.NewRouter(api, svc)
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func sessionCookie(rr *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rr.Result().Cookies() {
		if c.Name == "geo_session" || c.Name == "__Host-geo_session" {
			return c
		}
	}
	return nil
}

type bootstrapResult struct {
	OwnerID       string
	SessionID     string
	Cookie        *http.Cookie
	RecoveryCodes []string
	Authenticator *auth.SoftwareAuthenticator
}

func bootstrapOwner(t *testing.T, h http.Handler) bootstrapResult {
	t.Helper()
	wa := auth.NewTestAuthenticator(t, testRPID, testOrigin)

	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup/options", map[string]any{
		"bootstrap_token": testBootstrapToken,
		"display_name":    "Owner",
	}, nil)
	require.Equal(t, http.StatusOK, optsRR.Code, "setup/options body: %s", optsRR.Body.String())

	var opts auth.PublicKeyCredentialCreationOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))
	require.NotEmpty(t, opts.CeremonyID)
	require.NotEmpty(t, opts.Challenge)

	att, err := wa.CreateAttestation(opts.Challenge)
	require.NoError(t, err)

	bootRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": testBootstrapToken,
		"display_name":    "Owner",
		"ceremonyId":      opts.CeremonyID,
		"attestation":     att,
		"friendly_name":   "Primary passkey",
	}, nil)
	require.Equal(t, http.StatusCreated, bootRR.Code, "setup body: %s", bootRR.Body.String())

	cookie := sessionCookie(bootRR)
	require.NotNil(t, cookie)

	var resp struct {
		OwnerID       string   `json:"ownerId"`
		SessionID     string   `json:"sessionId"`
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	require.NoError(t, json.Unmarshal(bootRR.Body.Bytes(), &resp))
	require.NotEmpty(t, resp.OwnerID)
	require.NotEmpty(t, resp.SessionID)
	require.NotEmpty(t, resp.RecoveryCodes)

	return bootstrapResult{
		OwnerID:       resp.OwnerID,
		SessionID:     resp.SessionID,
		Cookie:        cookie,
		RecoveryCodes: resp.RecoveryCodes,
		Authenticator: wa,
	}
}

func TestBootstrapOnceOnlyHTTP(t *testing.T) {
	_, _, h := testAPI(t)

	boot := bootstrapOwner(t, h)
	require.NotNil(t, boot.Cookie)

	// Second setup/options attempt must fail with 409 Conflict.
	opts2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup/options", map[string]any{
		"bootstrap_token": testBootstrapToken,
		"display_name":    "Other",
	}, nil)
	require.Equal(t, http.StatusConflict, opts2.Code)

	// Second setup attempt must fail with 409 Conflict.
	rr2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": testBootstrapToken,
		"display_name":    "Other",
		"ceremonyId":      "00000000-0000-0000-0000-000000000000",
		"attestation":     map[string]any{},
	}, nil)
	require.Equal(t, http.StatusConflict, rr2.Code)

	me := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil)
	require.Equal(t, http.StatusOK, me.Code)
	var meBody map[string]any
	require.NoError(t, json.Unmarshal(me.Body.Bytes(), &meBody))
	require.Equal(t, true, meBody["setup_completed"])
	require.Equal(t, false, meBody["setup_required"])
}

// Regression test for Audit Repro 1:
// POST /api/v1/auth/login/verify with only ceremonyId (or credentialId: "scaffold")
// MUST return 401 and MUST NOT set geo_session.
func TestAuditRepro1ForgedOrMissingAssertionLoginRejected(t *testing.T) {
	_, _, h := testAPI(t)
	bootstrapOwner(t, h)

	// Start a real login ceremony.
	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, optsRR.Code)
	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))
	require.NotEmpty(t, opts.CeremonyID)

	// Attempt 1: only ceremonyId (missing assertion).
	rr1 := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rr1.Code)
	require.Nil(t, sessionCookie(rr1))

	// Attempt 2: credentialId: "scaffold" without assertion.
	rr2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"credentialId": "scaffold",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rr2.Code)
	require.Nil(t, sessionCookie(rr2))

	// Attempt 3: valid ceremonyId + scaffold credentialId without assertion.
	optsRR2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, optsRR2.Code)
	var opts2 auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR2.Body.Bytes(), &opts2))

	rr3 := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId":   opts2.CeremonyID,
		"credentialId": "scaffold",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rr3.Code)
	require.Nil(t, sessionCookie(rr3))
}

// Regression test for Audit Repro 2:
// Step-up without a valid cryptographic assertion MUST return 401, leave stepUp false,
// and GET /api/v1/admin/health MUST return 403 step_up_required.
func TestAuditRepro2ForgedStepUpRejectedAndAdminDenied(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	// Begin step-up ceremony.
	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{
		"step_up": true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, optsRR.Code)
	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))
	require.True(t, opts.StepUp)

	// Attempt step-up verify with missing assertion -> 401.
	badStepUp := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusUnauthorized, badStepUp.Code)

	// Confirm /auth/me still reports step_up_active: false.
	meRR := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, meRR.Code)
	var meBody map[string]any
	require.NoError(t, json.Unmarshal(meRR.Body.Bytes(), &meBody))
	require.Equal(t, false, meBody["step_up_active"])

	// GET /api/v1/admin/health must still return 403 step_up_required.
	adminRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, adminRR.Code)
	require.Contains(t, adminRR.Body.String(), "step_up_required")
}

// Regression test 3:
// Real WebAuthn bootstrap -> login -> step-up -> GET /api/v1/admin/health 200
// and GET /api/v1/admin/audit returns verified hash-chained events.
func TestRealWebAuthnBootstrapLoginStepUpAndVerifiedAudit(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	// 1. Fresh WebAuthn login with genuine assertion.
	loginOptsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, loginOptsRR.Code)
	var loginOpts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(loginOptsRR.Body.Bytes(), &loginOpts))

	loginAssertion, err := boot.Authenticator.CreateAssertion(loginOpts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)

	loginRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": loginOpts.CeremonyID,
		"assertion":  loginAssertion,
	}, nil)
	require.Equal(t, http.StatusOK, loginRR.Code, "login/verify body: %s", loginRR.Body.String())
	loginCookie := sessionCookie(loginRR)
	require.NotNil(t, loginCookie)

	// Before step-up, admin health is denied.
	deniedRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusForbidden, deniedRR.Code)
	require.Contains(t, deniedRR.Body.String(), "step_up_required")

	// 2. Mismatched sessionId in body during step-up must be rejected with 401.
	stepOptsBadRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, stepOptsBadRR.Code)
	var stepOptsBad auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(stepOptsBadRR.Body.Bytes(), &stepOptsBad))
	stepAssertBad, err := boot.Authenticator.CreateAssertion(stepOptsBad.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	mismatchRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": stepOptsBad.CeremonyID,
		"assertion":  stepAssertBad,
		"sessionId":  "00000000-0000-0000-0000-000000000099",
	}, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusUnauthorized, mismatchRR.Code)

	// 3. Real WebAuthn step-up on the active cookie session.
	stepOptsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{
		"step_up": true,
	}, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, stepOptsRR.Code)
	var stepOpts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(stepOptsRR.Body.Bytes(), &stepOpts))

	stepAssertion, err := boot.Authenticator.CreateAssertion(stepOpts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)

	stepVerifyRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": stepOpts.CeremonyID,
		"assertion":  stepAssertion,
	}, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, stepVerifyRR.Code, "step-up verify body: %s", stepVerifyRR.Body.String())
	var stepBody map[string]any
	require.NoError(t, json.Unmarshal(stepVerifyRR.Body.Bytes(), &stepBody))
	require.Equal(t, true, stepBody["stepUp"])

	// 4. Admin health returns 200.
	adminHealthRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, adminHealthRR.Code)

	// 5. Admin audit returns verified hash-chained events.
	auditRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/audit", nil, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, auditRR.Code)
	var auditBody struct {
		Events      []auth.AuditEvent `json:"events"`
		ChainStatus string            `json:"chain_status"`
	}
	require.NoError(t, json.Unmarshal(auditRR.Body.Bytes(), &auditBody))
	require.Equal(t, "verified", auditBody.ChainStatus)
	require.GreaterOrEqual(t, len(auditBody.Events), 4) // bootstrap, login, step_up, admin.access

	actions := map[string]bool{}
	for _, ev := range auditBody.Events {
		actions[ev.Action] = true
		require.NotEmpty(t, ev.Hash)
	}
	require.True(t, actions["owner.bootstrap"])
	require.True(t, actions["auth.login"])
	require.True(t, actions["auth.step_up"])
	require.True(t, actions["admin.access"])

	// 6. Admin config reports honest field encryption status & retention constants.
	cfgRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/config", nil, []*http.Cookie{loginCookie})
	require.Equal(t, http.StatusOK, cfgRR.Code)
	var cfgBody map[string]any
	require.NoError(t, json.Unmarshal(cfgRR.Body.Bytes(), &cfgBody))
	require.Equal(t, false, cfgBody["field_encryption_configured"])
	require.Equal(t, false, cfgBody["field_encryption_active"])
	require.Equal(t, float64(7), cfgBody["trip_retention_days"])
	require.Equal(t, float64(90), cfgBody["audit_retention_days"])
}

// Regression test 4:
// Consent enforcement on sessions/start and live state clearing on revoke.
func TestConsentEnforcementAndRevocationClearsLiveState(t *testing.T) {
	api, _, h := testAPI(t)
	var clearedDevices []string
	api.ClearLiveDevice = func(ctx context.Context, deviceID string) error {
		clearedDevices = append(clearedDevices, deviceID)
		return nil
	}

	boot := bootstrapOwner(t, h)

	// Enroll a device.
	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label":    "Phone",
		"platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll.Code)
	var enrollBody struct {
		DeviceID        string `json:"device_id"`
		EnrollmentToken string `json:"enrollment_token"`
	}
	require.NoError(t, json.Unmarshal(enroll.Body.Bytes(), &enrollBody))

	confirm := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/confirm", map[string]string{
		"enrollment_token":  enrollBody.EnrollmentToken,
		"device_public_key": auth.EncodeB64([]byte("pubkey")),
	}, nil)
	require.Equal(t, http.StatusOK, confirm.Code)

	// Without live_tracking consent -> 403 consent_denied.
	deniedLive := doJSON(t, h, http.MethodPost, "/api/v1/sessions/start", map[string]any{
		"device_id": enrollBody.DeviceID,
		"record":    false,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, deniedLive.Code)
	require.Contains(t, deniedLive.Body.String(), "consent_denied")

	// Grant live_tracking consent.
	grantLive := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "live_tracking",
		"granted": true,
		"version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grantLive.Code)

	// Live-only start succeeds now.
	okLive := doJSON(t, h, http.MethodPost, "/api/v1/sessions/start", map[string]any{
		"device_id": enrollBody.DeviceID,
		"record":    false,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, okLive.Code)

	// Recording start without trip_recording consent -> 403 consent_denied.
	deniedRec := doJSON(t, h, http.MethodPost, "/api/v1/sessions/start", map[string]any{
		"device_id": enrollBody.DeviceID,
		"record":    true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, deniedRec.Code)
	require.Contains(t, deniedRec.Body.String(), "consent_denied")

	// Grant trip_recording consent -> recording start succeeds.
	grantRec := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "trip_recording",
		"granted": true,
		"version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grantRec.Code)

	okRec := doJSON(t, h, http.MethodPost, "/api/v1/sessions/start", map[string]any{
		"device_id": enrollBody.DeviceID,
		"record":    true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, okRec.Code)

	// Revoke live_tracking -> clears live device state and hides device location.
	revRR := doJSON(t, h, http.MethodDelete, "/api/v1/consents/live_tracking", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNoContent, revRR.Code)
	require.Contains(t, clearedDevices, enrollBody.DeviceID)

	liveRR := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, liveRR.Code)
	var liveBody map[string]any
	require.NoError(t, json.Unmarshal(liveRR.Body.Bytes(), &liveBody))
	require.Equal(t, true, liveBody["consent_revoked"])
	require.Empty(t, liveBody["points"])

	devLocRR := doJSON(t, h, http.MethodGet, "/api/v1/locations/devices/"+enrollBody.DeviceID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusNotFound, devLocRR.Code)
}

// Regression test 5:
// 2 MiB JSON body to core-api is rejected with 413 payload_too_large.
func TestBodyCapRejects2MiBWith413(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	oversized := `{"name":"` + strings.Repeat("A", 2*1024*1024) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(oversized))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(boot.Cookie)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusRequestEntityTooLarge, rr.Code)
	require.Contains(t, rr.Body.String(), "payload_too_large")
}

// Regression test 6:
// GET /metrics returns 200 with Prometheus metrics output.
func TestMetricsEndpointReturns200(t *testing.T) {
	_, _, h := testAPI(t)

	// Hit healthz first so HTTP request counter is populated.
	rrHealth := doJSON(t, h, http.MethodGet, "/healthz", nil, nil)
	require.Equal(t, http.StatusOK, rrHealth.Code)

	rr := doJSON(t, h, http.MethodGet, "/metrics", nil, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), "geo_http_requests_total")
}

func TestRecoveryRateLimitReturns429OnSixthFailure(t *testing.T) {
	_, _, h := testAPI(t)
	bootstrapOwner(t, h)

	for i := 1; i <= 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/recovery", strings.NewReader(`{"code":"BAD-CODE-0000"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.10:50000"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code, "attempt %d", i)
	}

	req6 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/recovery", strings.NewReader(`{"code":"BAD-CODE-0000"}`))
	req6.Header.Set("Content-Type", "application/json")
	req6.RemoteAddr = "198.51.100.10:50000"
	rr6 := httptest.NewRecorder()
	h.ServeHTTP(rr6, req6)
	require.Equal(t, http.StatusTooManyRequests, rr6.Code)
	require.NotEmpty(t, rr6.Header().Get("Retry-After"))
	require.Contains(t, rr6.Body.String(), "rate_limited")
}

func TestRevokeDeviceHTTP(t *testing.T) {
	api, _, h := testAPI(t)
	clearedID := ""
	api.ClearLiveDevice = func(ctx context.Context, deviceID string) error {
		clearedID = deviceID
		return nil
	}

	boot := bootstrapOwner(t, h)

	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label":    "Phone",
		"platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll.Code)
	var enrollBody struct {
		DeviceID        string `json:"device_id"`
		EnrollmentToken string `json:"enrollment_token"`
	}
	require.NoError(t, json.Unmarshal(enroll.Body.Bytes(), &enrollBody))

	confirm := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/confirm", map[string]string{
		"enrollment_token":  enrollBody.EnrollmentToken,
		"device_public_key": auth.EncodeB64([]byte("pubkey")),
	}, nil)
	require.Equal(t, http.StatusOK, confirm.Code)
	var confirmBody map[string]any
	require.NoError(t, json.Unmarshal(confirm.Body.Bytes(), &confirmBody))
	require.Equal(t, enrollBody.DeviceID, confirmBody["device_id"])
	require.NotEmpty(t, confirmBody["device_token"])

	revoke := doJSON(t, h, http.MethodPost, "/api/v1/devices/"+enrollBody.DeviceID+"/revoke", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, revoke.Code)
	var revBody map[string]any
	require.NoError(t, json.Unmarshal(revoke.Body.Bytes(), &revBody))
	require.Equal(t, "revoked", revBody["status"])
	require.Equal(t, enrollBody.DeviceID, clearedID)
}

func TestUnauthorizedLocationDenial(t *testing.T) {
	_, _, h := testAPI(t)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, nil)
	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))

	boot := bootstrapOwner(t, h)

	rr2 := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, nil)
	require.Equal(t, http.StatusUnauthorized, rr2.Code)
	require.Equal(t, "no-store", rr2.Header().Get("Cache-Control"))

	ok := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, ok.Code)
	require.Equal(t, "no-store", ok.Header().Get("Cache-Control"))
	var liveBody map[string]any
	require.NoError(t, json.Unmarshal(ok.Body.Bytes(), &liveBody))
	points, okPoints := liveBody["points"].([]any)
	require.True(t, okPoints)
	require.Empty(t, points)
	require.NotEmpty(t, liveBody["generated_at"])
}

func TestLiveLocationsEmptyWithoutRedis(t *testing.T) {
	api, _, h := testAPI(t)
	require.Nil(t, api.Redis)

	boot := bootstrapOwner(t, h)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, rr.Code)
	var body struct {
		Points []any `json:"points"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Empty(t, body.Points)
}

func TestCreateGeofenceWithGeometry(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	radius := 150.0
	rr := doJSON(t, h, http.MethodPost, "/api/v1/geofences", map[string]any{
		"name":        "Home",
		"description": "Primary place",
		"center":      map[string]any{"latitude": 51.5, "longitude": -0.12},
		"radius_m":    radius,
		"triggers":    []string{"enter", "exit"},
		"enabled":     true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, rr.Code)

	var g map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &g))
	require.Equal(t, "Home", g["name"])
	require.NotEmpty(t, g["id"])
	require.NotEmpty(t, g["owner_id"])
	geom, ok := g["geometry"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "Polygon", geom["type"])
	coords, ok := geom["coordinates"].([]any)
	require.True(t, ok)
	require.NotEmpty(t, coords)
	require.Equal(t, radius, g["radius_m"])
	center, ok := g["center"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, 51.5, center["latitude"])

	// Polygon geofence with unclosed ring auto-closes to 4 coordinates.
	polyRR := doJSON(t, h, http.MethodPost, "/api/v1/geofences", map[string]any{
		"name": "Office Polygon",
		"geometry": map[string]any{
			"type": "Polygon",
			"coordinates": [][][]float64{
				{{-0.12, 51.50}, {-0.11, 51.50}, {-0.11, 51.51}},
			},
		},
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, polyRR.Code)
	var poly handlers.Geofence
	require.NoError(t, json.Unmarshal(polyRR.Body.Bytes(), &poly))
	require.Len(t, poly.Geometry.Coordinates, 1)
	require.Len(t, poly.Geometry.Coordinates[0], 4)
	require.Equal(t, poly.Geometry.Coordinates[0][0], poly.Geometry.Coordinates[0][3])

	// Degenerate polygon (<3 points) rejected with 400.
	badPolyRR := doJSON(t, h, http.MethodPost, "/api/v1/geofences", map[string]any{
		"name": "Bad Polygon",
		"geometry": map[string]any{
			"type": "Polygon",
			"coordinates": [][][]float64{
				{{-0.12, 51.50}, {-0.11, 51.50}},
			},
		},
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusBadRequest, badPolyRR.Code)

	list := doJSON(t, h, http.MethodGet, "/api/v1/geofences", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, list.Code)
	var listBody map[string]any
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &listBody))
	geos, ok := listBody["geofences"].([]any)
	require.True(t, ok)
	require.Len(t, geos, 2)
}

func TestAlertAck(t *testing.T) {
	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	alertID := "11111111-1111-1111-1111-111111111111"
	api.Resources.SeedAlert(handlers.Alert{
		ID:        alertID,
		OwnerID:   boot.OwnerID,
		Kind:      "geofence_enter",
		Severity:  "warning",
		Title:     "Entered Home",
		Body:      "Device entered geofence",
		CreatedAt: time.Now().UTC(),
	})

	ack := doJSON(t, h, http.MethodPost, "/api/v1/alerts/"+alertID+"/ack", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, ack.Code)
	var al map[string]any
	require.NoError(t, json.Unmarshal(ack.Body.Bytes(), &al))
	require.Equal(t, alertID, al["id"])
	require.NotNil(t, al["acked_at"])
}

func TestHealthEndpoints(t *testing.T) {
	_, _, h := testAPI(t)
	rr := doJSON(t, h, http.MethodGet, "/healthz", nil, nil)
	require.Equal(t, http.StatusOK, rr.Code)
	rr2 := doJSON(t, h, http.MethodGet, "/readyz", nil, nil)
	require.Equal(t, http.StatusOK, rr2.Code)
}

func TestAdminRequiresStepUp(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	denied := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusForbidden, denied.Code)

	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, optsRR.Code)
	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))

	assertion, err := boot.Authenticator.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	stepRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, stepRR.Code)

	allowed := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, allowed.Code)
}

type failingDBStore struct {
	*auth.MemoryStore
}

func (f *failingDBStore) GetSetupState(ctx context.Context) (auth.SetupState, error) {
	return auth.SetupState{}, auth.ErrDBUnavailable
}

func TestDBUnavailableMapsTo503(t *testing.T) {
	store := &failingDBStore{MemoryStore: auth.NewMemoryStore()}
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: testBootstrapToken,
		RPID:           testRPID,
		RPOrigins:      []string{testOrigin},
		CookieName:     "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: store}
	h := handlers.NewRouter(api, svc)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Contains(t, rr.Body.String(), "service_unavailable")
	require.Contains(t, rr.Body.String(), "database_unavailable")
}

func TestLiveLocationsRedisOutageIs503AndEmptyKeyStays200(t *testing.T) {
	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label":    "Phone",
		"platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll.Code)
	var enrollBody struct {
		DeviceID        string `json:"device_id"`
		EnrollmentToken string `json:"enrollment_token"`
	}
	require.NoError(t, json.Unmarshal(enroll.Body.Bytes(), &enrollBody))
	confirm := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/confirm", map[string]string{
		"enrollment_token":  enrollBody.EnrollmentToken,
		"device_public_key": auth.EncodeB64([]byte("pubkey")),
	}, nil)
	require.Equal(t, http.StatusOK, confirm.Code)
	grant := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "live_tracking",
		"granted": true,
		"version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grant.Code)

	mr := miniredis.RunT(t)
	api.Redis = redis.NewClient(fastRedisOptions(mr.Addr()))
	t.Cleanup(func() { _ = api.Redis.Close() })

	empty := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, empty.Code)
	require.Equal(t, "no-store", empty.Header().Get("Cache-Control"))
	var body struct {
		Points []any `json:"points"`
	}
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &body))
	require.Empty(t, body.Points)

	mr.Close()
	down := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusServiceUnavailable, down.Code)
	require.Equal(t, "no-store", down.Header().Get("Cache-Control"))
	require.Contains(t, down.Body.String(), "service_unavailable")
	require.Contains(t, down.Body.String(), "redis_unavailable")

	one := doJSON(t, h, http.MethodGet, "/api/v1/locations/devices/"+enrollBody.DeviceID, nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusServiceUnavailable, one.Code)
	require.Contains(t, one.Body.String(), "redis_unavailable")
	require.NotContains(t, one.Body.String(), "connect")

	trust := doJSON(t, h, http.MethodGet, "/api/v1/trust", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusServiceUnavailable, trust.Code)
	require.Contains(t, trust.Body.String(), "redis_unavailable")
	require.NotContains(t, trust.Body.String(), "127.0.0.1")

	// Recovery does not require a new process: a fresh client answers 200.
	mr2 := miniredis.RunT(t)
	api.Redis = redis.NewClient(fastRedisOptions(mr2.Addr()))
	t.Cleanup(func() { _ = api.Redis.Close() })
	again := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, again.Code)
	require.NoError(t, json.Unmarshal(again.Body.Bytes(), &body))
	require.Empty(t, body.Points)
}

// fastRedisOptions fails a closed server quickly. The default client retries
// for several seconds, which blows the race package timeout.
func fastRedisOptions(addr string) *redis.Options {
	return &redis.Options{
		Addr:         addr,
		MaxRetries:   -1,
		DialTimeout:  200 * time.Millisecond,
		ReadTimeout:  200 * time.Millisecond,
		WriteTimeout: 200 * time.Millisecond,
	}
}

// wrapRedisErrHook wraps every Redis error so a test can prove errors.Is
// still separates redis.Nil from a transport failure.
type wrapRedisErrHook struct{}

func (wrapRedisErrHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := next(ctx, network, addr)
		if err != nil {
			return nil, fmt.Errorf("redis transport: %w", err)
		}
		return conn, nil
	}
}

func (wrapRedisErrHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		err := next(ctx, cmd)
		if err != nil {
			return fmt.Errorf("redis transport: %w", err)
		}
		return nil
	}
}

func (wrapRedisErrHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestLiveRedisWrappedNilIsEmptyAndWrappedTransportIs503(t *testing.T) {
	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)
	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label":    "Phone",
		"platform": "android",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusCreated, enroll.Code)
	var enrollBody struct {
		EnrollmentToken string `json:"enrollment_token"`
	}
	require.NoError(t, json.Unmarshal(enroll.Body.Bytes(), &enrollBody))
	confirm := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/confirm", map[string]string{
		"enrollment_token":  enrollBody.EnrollmentToken,
		"device_public_key": auth.EncodeB64([]byte("pubkey")),
	}, nil)
	require.Equal(t, http.StatusOK, confirm.Code)
	grant := doJSON(t, h, http.MethodPut, "/api/v1/consents", map[string]any{
		"purpose": "live_tracking",
		"granted": true,
		"version": "1",
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, grant.Code)

	mr := miniredis.RunT(t)
	client := redis.NewClient(fastRedisOptions(mr.Addr()))
	client.AddHook(wrapRedisErrHook{})
	api.Redis = client
	t.Cleanup(func() { _ = client.Close() })

	empty := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, empty.Code)
	var body struct {
		Points []any `json:"points"`
	}
	require.NoError(t, json.Unmarshal(empty.Body.Bytes(), &body))
	require.Empty(t, body.Points)
	require.NotContains(t, empty.Body.String(), "redis.Nil")

	mr.Close()
	down := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusServiceUnavailable, down.Code)
	require.Contains(t, down.Body.String(), "redis_unavailable")
	require.NotContains(t, down.Body.String(), "redis transport")
	require.NotContains(t, down.Body.String(), "connection refused")

	trust := doJSON(t, h, http.MethodGet, "/api/v1/trust", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusServiceUnavailable, trust.Code)
	require.NotContains(t, trust.Body.String(), "redis transport")
}

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/stretchr/testify/require"
)

func testAPI(t *testing.T) (*handlers.API, *auth.Service, http.Handler) {
	t.Helper()
	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "bootstrap-secret-test",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost"},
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
	hasSession := false
	for _, c := range cookies {
		req.AddCookie(c)
		if c != nil && c.Name == "geo_session" && c.Value != "" {
			hasSession = true
		}
	}
	// Cookie-authenticated mutations require a matching double-submit token.
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		if hasSession {
			req.AddCookie(&http.Cookie{Name: "geo_csrf", Value: "test-csrf-token"})
			req.Header.Set("X-CSRF-Token", "test-csrf-token")
		}
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func sessionCookie(rr *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rr.Result().Cookies() {
		if c.Name == "geo_session" {
			return c
		}
	}
	return nil
}

func TestBootstrapOnceOnlyHTTP(t *testing.T) {
	_, _, h := testAPI(t)

	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	require.Equal(t, http.StatusCreated, rr.Code)
	require.NotNil(t, sessionCookie(rr))

	rr2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Other",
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

func TestRevokeDeviceHTTP(t *testing.T) {
	api, _, h := testAPI(t)
	clearedID := ""
	api.ClearLiveDevice = func(ctx context.Context, deviceID string) error {
		clearedID = deviceID
		return nil
	}

	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	require.Equal(t, http.StatusCreated, boot.Code)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	enroll := doJSON(t, h, http.MethodPost, "/api/v1/devices/enroll/start", map[string]string{
		"label":    "Phone",
		"platform": "android",
	}, []*http.Cookie{cookie})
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

	revoke := doJSON(t, h, http.MethodPost, "/api/v1/devices/"+enrollBody.DeviceID+"/revoke", nil, []*http.Cookie{cookie})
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

	// Even after setup, missing cookie is denied.
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	require.Equal(t, http.StatusCreated, boot.Code)

	rr2 := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, nil)
	require.Equal(t, http.StatusUnauthorized, rr2.Code)
	require.Equal(t, "no-store", rr2.Header().Get("Cache-Control"))

	cookie := sessionCookie(boot)
	ok := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{cookie})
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

	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, rr.Code)
	var body struct {
		Points []any `json:"points"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Empty(t, body.Points)
}

func TestCreateGeofenceWithGeometry(t *testing.T) {
	_, _, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	radius := 150.0
	rr := doJSON(t, h, http.MethodPost, "/api/v1/geofences", map[string]any{
		"name":        "Home",
		"description": "Primary place",
		"center":      map[string]any{"latitude": 51.5, "longitude": -0.12},
		"radius_m":    radius,
		"triggers":    []string{"enter", "exit"},
		"enabled":     true,
	}, []*http.Cookie{cookie})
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

	list := doJSON(t, h, http.MethodGet, "/api/v1/geofences", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, list.Code)
	var listBody map[string]any
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &listBody))
	geos, ok := listBody["geofences"].([]any)
	require.True(t, ok)
	require.Len(t, geos, 1)
}

func TestAlertAck(t *testing.T) {
	api, _, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	var me map[string]any
	require.NoError(t, json.Unmarshal(boot.Body.Bytes(), &me))
	ownerID, _ := me["ownerId"].(string)
	if ownerID == "" {
		ownerID, _ = me["owner_id"].(string)
	}
	if ownerID == "" {
		// Resolve from session via devices/list path: seed with store owner from auth.
		sess, err := api.Auth.ResolveSession(context.Background(), cookie.Value)
		require.NoError(t, err)
		ownerID = sess.OwnerID
	}

	alertID := "11111111-1111-1111-1111-111111111111"
	api.Resources.SeedAlert(handlers.Alert{
		ID:        alertID,
		OwnerID:   ownerID,
		Kind:      "geofence_enter",
		Severity:  "warning",
		Title:     "Entered Home",
		Body:      "Device entered geofence",
		CreatedAt: time.Now().UTC(),
	})

	ack := doJSON(t, h, http.MethodPost, "/api/v1/alerts/"+alertID+"/ack", nil, []*http.Cookie{cookie})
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
	_, svc, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
		"attestation":     map[string]any{},
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	denied := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusForbidden, denied.Code)

	// Directly set step-up on session for scaffold (ceremony would do this).
	sess, err := svc.ResolveSession(context.Background(), cookie.Value)
	require.NoError(t, err)
	require.NoError(t, svc.Store.SetStepUp(context.Background(), sess.ID, time.Now().Add(5*time.Minute)))

	allowed := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, allowed.Code)
}

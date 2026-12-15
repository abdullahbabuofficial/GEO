package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/stretchr/testify/require"
)

func TestSetupAndLogin503WhenDatabaseUnavailable(t *testing.T) {
	store := auth.NewUnavailableStore(auth.ErrDBUnavailable)
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "bootstrap-secret-test",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost"},
		SessionTTL:     time.Hour,
		StepUpTTL:      10 * time.Minute,
		CeremonyTTL:    5 * time.Minute,
		CookieName:     "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: store}
	h := handlers.NewRouter(api, svc)

	for _, tc := range []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, "/api/v1/auth/me", nil},
		{http.MethodPost, "/api/v1/auth/setup", map[string]any{
			"bootstrap_token": "bootstrap-secret-test",
			"display_name":    "Owner",
			"attestation":     map[string]any{},
		}},
		{http.MethodPost, "/api/v1/auth/login/options", map[string]any{}},
		{http.MethodPost, "/api/v1/auth/login/verify", map[string]any{"ceremonyId": "not-a-passkey"}},
	} {
		rr := doJSON(t, h, tc.method, tc.path, tc.body, nil)
		require.Equal(t, http.StatusServiceUnavailable, rr.Code, tc.path)
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
		require.Equal(t, "service_unavailable", body.Error.Code, tc.path)
		require.Equal(t, "database_unavailable", body.Error.Message, tc.path)
		require.NotContains(t, rr.Body.String(), "passkey")
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "geo_session", Value: "not-a-real-session"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
}

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/stretchr/testify/require"
)

type failingOwnerStore struct {
	*auth.MemoryStore
	ownerErr error
}

func (f *failingOwnerStore) GetSetupState(ctx context.Context) (auth.SetupState, error) {
	if f.ownerErr != nil {
		return auth.SetupState{}, f.ownerErr
	}
	return f.MemoryStore.GetSetupState(ctx)
}

func (f *failingOwnerStore) GetOwner(ctx context.Context) (*auth.Owner, error) {
	if f.ownerErr != nil {
		return nil, f.ownerErr
	}
	return f.MemoryStore.GetOwner(ctx)
}

func TestMeReturnsNoStoreAnd503OnDatabaseOutage(t *testing.T) {
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")

	mem := auth.NewMemoryStore()
	fStore := &failingOwnerStore{
		MemoryStore: mem,
		ownerErr:    fmt.Errorf("dial tcp 127.0.0.1:5432: connection refused"),
	}
	svc := &auth.Service{
		Store:      fStore,
		RPID:       testRPID,
		RPOrigins:  []string{testOrigin},
		SessionTTL: auth.DefaultSessionTTL(),
		CookieName: "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: fStore}
	h := handlers.NewRouter(api, svc)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
}

func TestForwardedHostSelectsAllowlistedOriginWhenBrowserOriginIsAbsent(t *testing.T) {
	_, _, h := testAPI(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup/options", strings.NewReader(`{"bootstrap_token":"`+testBootstrapToken+`","display_name":"Owner"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-Proto", "http")
	req.Header.Set("X-Forwarded-Host", "localhost")
	req.Header.Set("X-Forwarded-Port", "5173")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code, "body: %s", rr.Body.String())
	var opts auth.PublicKeyCredentialCreationOptions
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &opts))
	require.Equal(t, "localhost", opts.RP.ID)
}

func TestStepUpOptionsAndVerifyRejectUnauthenticatedCaller(t *testing.T) {
	_, _, h := testAPI(t)
	_ = bootstrapOwner(t, h)

	// Unauthenticated caller must not be allowed to start a step-up ceremony.
	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{
		"step_up": true,
	}, nil)
	require.Equal(t, http.StatusUnauthorized, optsRR.Code)

	// Unauthenticated caller asserting step_up: true on verify must be rejected.
	verifyRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": "missing",
		"step_up":    true,
		"assertion":  map[string]any{},
	}, nil)
	require.Equal(t, http.StatusUnauthorized, verifyRR.Code)
}

func TestStepUpLoginVerifyReturnsStepUpExpiresAt(t *testing.T) {
	_, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)

	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{
		"step_up": true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, optsRR.Code)

	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))

	assertion, err := boot.Authenticator.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)

	verifyRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
		"step_up":    true,
	}, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusOK, verifyRR.Code, "body: %s", verifyRR.Body.String())

	var body map[string]any
	require.NoError(t, json.Unmarshal(verifyRR.Body.Bytes(), &body))
	require.Equal(t, true, body["stepUp"])
	require.NotEmpty(t, body["step_up_expires_at"])
}

func TestAdminAuditSupportsCursorPaginationAndValidation(t *testing.T) {
	api, _, h := testAPI(t)
	boot := bootstrapOwner(t, h)
	elevateStepUp(t, h, boot)

	for i := 0; i < 4; i++ {
		_, err := api.Store.AppendAuditEvent(context.Background(), auth.AuditEvent{
			OwnerID:      boot.OwnerID,
			Actor:        "owner",
			Action:       fmt.Sprintf("custom.event.%d", i),
			ResourceType: "device",
			ResourceID:   fmt.Sprintf("dev-%d", i),
		})
		require.NoError(t, err)
	}

	badRR := doJSON(t, h, http.MethodGet, "/api/v1/admin/audit?cursor=not-int", nil, []*http.Cookie{boot.Cookie})
	require.Equal(t, http.StatusBadRequest, badRR.Code)

	seen := make([]string, 0)
	cursor := ""
	for page := 0; page < 10; page++ {
		url := "/api/v1/admin/audit?limit=2"
		if cursor != "" {
			url += "&cursor=" + cursor
		}
		rr := doJSON(t, h, http.MethodGet, url, nil, []*http.Cookie{boot.Cookie})
		require.Equal(t, http.StatusOK, rr.Code, "page %d body: %s", page, rr.Body.String())

		var resp struct {
			Events      []auth.AuditEvent `json:"events"`
			NextCursor  string            `json:"next_cursor"`
			ChainStatus string            `json:"chain_status"`
		}
		require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
		require.LessOrEqual(t, len(resp.Events), 2)
		if len(resp.Events) > 0 && len(resp.Events[len(resp.Events)-1].PrevHash) == 0 {
			require.Equal(t, "verified", resp.ChainStatus)
		} else if len(resp.Events) > 0 {
			require.Equal(t, "unverified", resp.ChainStatus, "a page that stops before genesis is not fully verified")
		}
		for _, ev := range resp.Events {
			seen = append(seen, fmt.Sprintf("%d:%s", ev.ID, ev.Action))
		}
		if resp.NextCursor == "" {
			break
		}
		cursor = resp.NextCursor
	}
	require.GreaterOrEqual(t, len(seen), 5)
	require.Contains(t, strings.Join(seen, ","), "custom.event.3")
	require.Contains(t, strings.Join(seen, ","), "custom.event.0")
}

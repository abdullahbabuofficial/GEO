package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestSetupRerunAndSessionFixation(t *testing.T) {
	_, svc, h := testAPI(t)
	attacker := &http.Cookie{Name: "geo_session", Value: "attacker-fixed-token"}
	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, []*http.Cookie{attacker})
	require.Equal(t, http.StatusCreated, rr.Code)
	issued := sessionCookie(rr)
	require.NotNil(t, issued)
	require.NotEqual(t, attacker.Value, issued.Value)

	// The pre-set token was never bound to the owner.
	_, err := svc.ResolveSession(context.Background(), attacker.Value)
	require.Error(t, err)

	again := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Other",
	}, nil)
	require.Equal(t, http.StatusConflict, again.Code)
}

func TestSessionExpiryAndRevocation(t *testing.T) {
	_, svc, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)

	sess, err := svc.ResolveSession(context.Background(), cookie.Value)
	require.NoError(t, err)

	// Expire the stored session in place.
	stored, err := svc.Store.GetSessionByID(context.Background(), sess.ID)
	require.NoError(t, err)
	stored.ExpiresAt = time.Now().Add(-time.Second)
	require.NoError(t, svc.Store.CreateSession(context.Background(), *stored))
	// CreateSession overwrites by id but the hash index still points at it.
	_, err = svc.ResolveSession(context.Background(), cookie.Value)
	require.ErrorIs(t, err, auth.ErrSessionExpired)

	expired := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusUnauthorized, expired.Code)

	// Fresh session, then revoke.
	boot2 := doJSON(t, h, http.MethodPost, "/api/v1/auth/recovery", map[string]any{
		"code": "not-a-code",
	}, nil)
	require.Equal(t, http.StatusUnauthorized, boot2.Code)

	// Re-bootstrap is closed. Issue a session directly to test revocation.
	token, hash, err := auth.NewSessionToken()
	require.NoError(t, err)
	_, refresh, err := auth.NewSessionToken()
	require.NoError(t, err)
	id := "sess-revoke"
	require.NoError(t, svc.Store.CreateSession(context.Background(), auth.Session{
		ID:               id,
		OwnerID:          sess.OwnerID,
		TokenHash:        hash,
		CreatedAt:        time.Now().UTC(),
		ExpiresAt:        time.Now().Add(time.Hour),
		RefreshTokenHash: refresh,
	}))
	live := &http.Cookie{Name: "geo_session", Value: token}
	ok := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{live})
	require.Equal(t, http.StatusOK, ok.Code)
	require.NoError(t, svc.RevokeSession(context.Background(), sess.OwnerID, id))
	denied := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{live})
	require.Equal(t, http.StatusUnauthorized, denied.Code)
}

func TestAdminStepUpCannotBeBoundToAnotherSession(t *testing.T) {
	_, svc, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)
	sess, err := svc.ResolveSession(context.Background(), cookie.Value)
	require.NoError(t, err)

	denied := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusForbidden, denied.Code)

	// Anonymous step-up ceremony is rejected.
	anon := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, nil)
	require.Equal(t, http.StatusUnauthorized, anon.Code)

	// A ceremony minted with the cookie must not elevate a different session id.
	opts := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, opts.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(opts.Body.Bytes(), &body))
	ceremonyID, _ := body["ceremonyId"].(string)
	require.NotEmpty(t, ceremonyID)

	other := "00000000-0000-4000-8000-000000000099"
	hijack := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": ceremonyID,
		"sessionId":  other,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusUnauthorized, hijack.Code)

	// Reuse of the same ceremony id fails even for the real session.
	// The failed verify above consumed it only if it reached TakeCeremony.
	// The handler rejects before TakeCeremony when the session id mismatches,
	// so the ceremony is still live. Finish it once, then replay.
	ok := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": ceremonyID,
		"sessionId":  sess.ID,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, ok.Code)
	replay := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": ceremonyID,
		"sessionId":  sess.ID,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusBadRequest, replay.Code)

	allowed := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, allowed.Code)
}

func TestRecoveryRateLimit(t *testing.T) {
	_, svc, h := testAPI(t)
	svc.RecoveryMax = 3
	svc.RecoveryWindow = time.Minute
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	require.Equal(t, http.StatusCreated, boot.Code)

	for i := 0; i < 3; i++ {
		rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/recovery", map[string]any{"code": "wrong-code"}, nil)
		require.Equal(t, http.StatusUnauthorized, rr.Code, "attempt %d", i)
	}
	blocked := doJSON(t, h, http.MethodPost, "/api/v1/auth/recovery", map[string]any{"code": "wrong-code"}, nil)
	require.Equal(t, http.StatusTooManyRequests, blocked.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(blocked.Body.Bytes(), &body))
	errObj, _ := body["error"].(map[string]any)
	require.Equal(t, "rate_limited", errObj["code"])
}

func TestWebAuthnChallengeReuse(t *testing.T) {
	_, _, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	cookie := sessionCookie(boot)
	opts := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, opts.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(opts.Body.Bytes(), &body))
	ceremonyID, _ := body["ceremonyId"].(string)
	require.NotEmpty(t, ceremonyID)

	first := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId":   ceremonyID,
		"credentialId": "scaffold",
	}, nil)
	require.Equal(t, http.StatusOK, first.Code)
	second := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId":   ceremonyID,
		"credentialId": "scaffold",
	}, nil)
	require.Equal(t, http.StatusBadRequest, second.Code)
	_ = cookie
}

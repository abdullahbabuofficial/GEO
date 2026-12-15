package handlers_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestLoginVerifyRejectsCeremonyIDOnlyHTTP(t *testing.T) {
	_, svc, h := testAPI(t)
	bootstrapHTTP(t, h, svc)

	for _, body := range []map[string]any{
		nil,
		{"credentialId": "scaffold"},
		{"credentialId": "not-a-real-passkey"},
	} {
		opts := beginLoginHTTP(t, h, false, nil)
		payload := map[string]any{"ceremonyId": opts.CeremonyID}
		for k, v := range body {
			payload[k] = v
		}
		rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", payload, nil)
		require.Equal(t, http.StatusUnauthorized, rr.Code, rr.Body.String())
		require.Nil(t, sessionCookie(rr))
	}

	me := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil)
	require.Equal(t, http.StatusOK, me.Code)
	var meBody map[string]any
	require.NoError(t, json.Unmarshal(me.Body.Bytes(), &meBody))
	require.Equal(t, false, meBody["authenticated"])
}

func TestValidAssertionIssuesOneSessionHTTP(t *testing.T) {
	_, svc, h := testAPI(t)
	_, soft, _ := bootstrapHTTP(t, h, svc)
	opts := beginLoginHTTP(t, h, false, nil)
	assertion := assertHTTP(t, svc, soft, opts, 1)
	body := map[string]any{"ceremonyId": opts.CeremonyID, "assertion": assertion}

	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", body, nil)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	cookie := sessionCookie(rr)
	require.NotNil(t, cookie)
	var verified map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &verified))
	require.Equal(t, false, verified["stepUp"])

	me := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, me.Code)
	var meBody map[string]any
	require.NoError(t, json.Unmarshal(me.Body.Bytes(), &meBody))
	require.Equal(t, true, meBody["authenticated"])

	replay := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", body, nil)
	require.NotEqual(t, http.StatusOK, replay.Code)
	require.Nil(t, sessionCookie(replay))
}

func TestStepUpRequiresAssertionHTTP(t *testing.T) {
	_, svc, h := testAPI(t)
	_, soft, cookie := bootstrapHTTP(t, h, svc)

	denied := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusForbidden, denied.Code)
	require.Contains(t, denied.Body.String(), "step_up_required")

	opts := beginLoginHTTP(t, h, true, []*http.Cookie{cookie})
	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusUnauthorized, rr.Code, rr.Body.String())
	require.Nil(t, sessionCookie(rr))

	still := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusForbidden, still.Code)
	require.Contains(t, still.Body.String(), "step_up_required")

	opts = beginLoginHTTP(t, h, true, []*http.Cookie{cookie})
	assertion := assertHTTP(t, svc, soft, opts, 1)
	mismatch := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"sessionId":  "00000000-0000-0000-0000-000000000000",
		"assertion":  assertion,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusUnauthorized, mismatch.Code, mismatch.Body.String())
	require.Nil(t, sessionCookie(mismatch))

	opts = beginLoginHTTP(t, h, true, []*http.Cookie{cookie})
	assertion = assertHTTP(t, svc, soft, opts, 1)
	ok := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, ok.Code, ok.Body.String())
	var step map[string]any
	require.NoError(t, json.Unmarshal(ok.Body.Bytes(), &step))
	require.Equal(t, true, step["stepUp"])
	require.Nil(t, sessionCookie(ok))

	allowed := doJSON(t, h, http.MethodGet, "/api/v1/admin/health", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, allowed.Code, allowed.Body.String())
}

func TestBootstrapRejectsFakePublicKeyHTTP(t *testing.T) {
	_, svc, h := testAPI(t)
	optsRR := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup/options", map[string]any{}, nil)
	require.Equal(t, http.StatusOK, optsRR.Code, optsRR.Body.String())
	var opts auth.PublicKeyCredentialCreationOptions
	require.NoError(t, json.Unmarshal(optsRR.Body.Bytes(), &opts))

	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": svc.BootstrapToken,
		"display_name":    "Owner",
		"ceremony_id":     opts.CeremonyID,
		"credential_id":   "scaffold",
		"public_key":      auth.EncodeB64([]byte("not-a-cose-key")),
		"attestation": map[string]any{
			"publicKey": "not-a-cose-key",
		},
	}, nil)
	require.Equal(t, http.StatusUnauthorized, rr.Code, rr.Body.String())
	require.Nil(t, sessionCookie(rr))

	me := doJSON(t, h, http.MethodGet, "/api/v1/auth/me", nil, nil)
	var meBody map[string]any
	require.NoError(t, json.Unmarshal(me.Body.Bytes(), &meBody))
	require.Equal(t, false, meBody["setup_completed"])
	require.Equal(t, true, meBody["setup_required"])
}

func TestFloodFromOneIPDoesNotEvictAnotherHTTP(t *testing.T) {
	_, svc, h := testAPI(t)
	bootstrapHTTP(t, h, svc)

	owner := doJSONFrom(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil, "203.0.113.10:1000", "")
	require.Equal(t, http.StatusOK, owner.Code, owner.Body.String())
	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(owner.Body.Bytes(), &opts))

	saw429 := false
	for i := 0; i < 12; i++ {
		// Spoofed X-Forwarded-For must not move this flood onto the owner's address.
		rr := doJSONFrom(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, nil, "203.0.113.20:1000", "203.0.113.10")
		switch rr.Code {
		case http.StatusOK:
		case http.StatusTooManyRequests:
			saw429 = true
			require.Contains(t, rr.Body.String(), "rate_limited")
		default:
			t.Fatalf("flood status %d: %s", rr.Code, rr.Body.String())
		}
	}
	require.True(t, saw429)

	kept := doJSONFrom(t, h, http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
	}, nil, "203.0.113.10:1000", "203.0.113.20")
	require.Equal(t, http.StatusUnauthorized, kept.Code, kept.Body.String())
}

func doJSONFrom(t *testing.T, h http.Handler, method, path string, body any, cookies []*http.Cookie, remote, forwardedFor string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.RemoteAddr = remote
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	out := httptest.NewRecorder()
	h.ServeHTTP(out, req)
	return out
}

func beginLoginHTTP(t *testing.T, h http.Handler, stepUp bool, cookies []*http.Cookie) auth.PublicKeyCredentialRequestOptions {
	t.Helper()
	rr := doJSON(t, h, http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": stepUp}, cookies)
	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	var opts auth.PublicKeyCredentialRequestOptions
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &opts))
	require.NotEmpty(t, opts.CeremonyID)
	require.NotEmpty(t, opts.Challenge)
	return opts
}

func assertHTTP(t *testing.T, svc *auth.Service, soft *auth.SoftwareAuthenticator, opts auth.PublicKeyCredentialRequestOptions, count uint32) auth.Assertion {
	t.Helper()
	assertion, err := soft.Assert(auth.SoftwareCeremony{
		RPID:      svc.RPID,
		Origin:    svc.RPOrigins[0],
		Challenge: opts.Challenge,
		SignCount: count,
	})
	require.NoError(t, err)
	return assertion
}

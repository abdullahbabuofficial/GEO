package middleware_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCSRFMatrixAcrossContentTypes(t *testing.T) {
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := middleware.CSRF(okHandler)

	// Mint a CSRF cookie via GET first.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	getRR := httptest.NewRecorder()
	h.ServeHTTP(getRR, getReq)
	require.Equal(t, http.StatusOK, getRR.Code)

	var csrfCookie *http.Cookie
	for _, c := range getRR.Result().Cookies() {
		if c.Name == "geo_csrf" {
			csrfCookie = c
			break
		}
	}
	require.NotNil(t, csrfCookie)
	require.NotEmpty(t, csrfCookie.Value)

	contentTypes := []string{
		"application/json",
		"application/x-www-form-urlencoded",
		"text/plain",
		"",
	}
	methods := []string{
		http.MethodPost,
		http.MethodPut,
		http.MethodPatch,
		http.MethodDelete,
	}

	for _, ct := range contentTypes {
		for _, method := range methods {
			ctLabel := ct
			if ctLabel == "" {
				ctLabel = "empty"
			}
			t.Run(method+"_"+ctLabel+"_missing_header", func(t *testing.T) {
				req := httptest.NewRequest(method, "/api/v1/consents", strings.NewReader("a=1"))
				if ct != "" {
					req.Header.Set("Content-Type", ct)
				}
				req.AddCookie(csrfCookie)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, req)
				require.Equal(t, http.StatusForbidden, rr.Code)
				require.Contains(t, rr.Body.String(), "csrf_required")
			})

			t.Run(method+"_"+ctLabel+"_mismatched_header", func(t *testing.T) {
				req := httptest.NewRequest(method, "/api/v1/consents", strings.NewReader("a=1"))
				if ct != "" {
					req.Header.Set("Content-Type", ct)
				}
				req.AddCookie(csrfCookie)
				req.Header.Set("X-CSRF-Token", "wrong-token")
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, req)
				require.Equal(t, http.StatusForbidden, rr.Code)
				require.Contains(t, rr.Body.String(), "csrf_required")
			})

			t.Run(method+"_"+ctLabel+"_matching_header", func(t *testing.T) {
				req := httptest.NewRequest(method, "/api/v1/consents", strings.NewReader("a=1"))
				if ct != "" {
					req.Header.Set("Content-Type", ct)
				}
				req.AddCookie(csrfCookie)
				req.Header.Set("X-CSRF-Token", csrfCookie.Value)
				rr := httptest.NewRecorder()
				h.ServeHTTP(rr, req)
				require.Equal(t, http.StatusOK, rr.Code)
			})
		}
	}
}

func TestHostCookiePrefixProductionVsDevelopment(t *testing.T) {
	t.Run("production_sets_host_prefixed_secure_cookies", func(t *testing.T) {
		t.Setenv("GEO_ENV", "production")
		t.Setenv("GEO_COOKIE_SECURE", "")

		rr := httptest.NewRecorder()
		middleware.SetSessionCookie(rr, "geo_session", "tok-prod", time.Now().UTC().Add(time.Hour))
		cookies := rr.Result().Cookies()
		require.Len(t, cookies, 1)
		c := cookies[0]
		require.Equal(t, "__Host-geo_session", c.Name)
		require.True(t, c.Secure)
		require.True(t, c.HttpOnly)
		require.Equal(t, "/", c.Path)
		require.Empty(t, c.Domain)
		require.Equal(t, http.SameSiteLaxMode, c.SameSite)

		// CSRF cookie in production also uses __Host- prefix + Secure.
		csrfRR := httptest.NewRecorder()
		h := middleware.CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		h.ServeHTTP(csrfRR, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
		var csrfCookie *http.Cookie
		for _, ck := range csrfRR.Result().Cookies() {
			if ck.Name == "__Host-geo_csrf" {
				csrfCookie = ck
			}
		}
		require.NotNil(t, csrfCookie)
		require.True(t, csrfCookie.Secure)
		require.Equal(t, "/", csrfCookie.Path)
		require.Empty(t, csrfCookie.Domain)

		// Clearing clears both __Host-geo_session and geo_session.
		clearRR := httptest.NewRecorder()
		middleware.ClearSessionCookie(clearRR, "geo_session")
		names := map[string]bool{}
		for _, ck := range clearRR.Result().Cookies() {
			names[ck.Name] = true
			require.Equal(t, -1, ck.MaxAge)
		}
		require.True(t, names["__Host-geo_session"])
		require.True(t, names["geo_session"])
	})

	t.Run("development_sets_non_secure_geo_session", func(t *testing.T) {
		t.Setenv("GEO_ENV", "development")
		t.Setenv("GEO_COOKIE_SECURE", "")
		t.Setenv("GEO_PUBLIC_URL", "http://localhost:5173")

		rr := httptest.NewRecorder()
		middleware.SetSessionCookie(rr, "geo_session", "tok-dev", time.Now().UTC().Add(time.Hour))
		cookies := rr.Result().Cookies()
		require.Len(t, cookies, 1)
		c := cookies[0]
		require.Equal(t, "geo_session", c.Name)
		require.False(t, c.Secure)
		require.True(t, c.HttpOnly)
		require.Equal(t, "/", c.Path)
		require.Empty(t, c.Domain)
		require.Equal(t, http.SameSiteLaxMode, c.SameSite)
	})

	t.Run("session_middleware_accepts_host_cookie_and_fallback", func(t *testing.T) {
		store := auth.NewMemoryStore()
		svc := &auth.Service{Store: store, CookieName: "geo_session"}
		token, hash, err := auth.NewSessionToken()
		require.NoError(t, err)
		sess := auth.Session{
			ID:        uuid.NewString(),
			OwnerID:   uuid.NewString(),
			TokenHash: hash,
			CreatedAt: time.Now().UTC(),
			ExpiresAt: time.Now().UTC().Add(time.Hour),
		}
		require.NoError(t, store.CreateSession(context.Background(), sess))

		h := middleware.Session(svc)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s := middleware.SessionFrom(r.Context())
			require.NotNil(t, s)
			require.Equal(t, sess.ID, s.ID)
			w.WriteHeader(http.StatusOK)
		}))

		for _, cname := range []string{"__Host-geo_session", "geo_session"} {
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			req.AddCookie(&http.Cookie{Name: cname, Value: token})
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			require.Equal(t, http.StatusOK, rr.Code)
		}
	})
}

func TestRequireStepUp(t *testing.T) {
	h := middleware.RequireStepUp(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Unauthenticated -> 401.
	rrNoAuth := httptest.NewRecorder()
	h.ServeHTTP(rrNoAuth, httptest.NewRequest(http.MethodGet, "/api/v1/admin/health", nil))
	require.Equal(t, http.StatusUnauthorized, rrNoAuth.Code)

	// Authenticated without step-up -> 403 step_up_required.
	sess := &auth.Session{
		ID:        uuid.NewString(),
		OwnerID:   uuid.NewString(),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/health", nil)
	req = req.WithContext(context.WithValue(req.Context(), middleware.SessionKey, sess))
	rrDenied := httptest.NewRecorder()
	h.ServeHTTP(rrDenied, req)
	require.Equal(t, http.StatusForbidden, rrDenied.Code)
	require.Contains(t, rrDenied.Body.String(), "step_up_required")

	// Authenticated with valid step-up -> 200.
	exp := time.Now().UTC().Add(5 * time.Minute)
	sess.StepUpExpiresAt = &exp
	rrAllowed := httptest.NewRecorder()
	h.ServeHTTP(rrAllowed, req)
	require.Equal(t, http.StatusOK, rrAllowed.Code)
}

func TestRequestIDValidation(t *testing.T) {
	var seenID string
	h := middleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = middleware.RequestIDFrom(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("preserves_safe_request_id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("X-Request-ID", "trace_abc-123.456")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, "trace_abc-123.456", rr.Header().Get("X-Request-ID"))
		require.Equal(t, "trace_abc-123.456", seenID)
	})

	t.Run("replaces_malicious_crlf_and_short_headers", func(t *testing.T) {
		badValues := []string{
			"bad\r\nX-Injected: true",
			"bad\nlog-injection",
			"short",
			strings.Repeat("a", 65),
			"bad space value 12345",
			"",
		}
		for _, bad := range badValues {
			req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			if bad != "" {
				req.Header.Set("X-Request-ID", bad)
			}
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			got := rr.Header().Get("X-Request-ID")
			require.NotEqual(t, bad, got)
			_, err := uuid.Parse(got)
			require.NoError(t, err, "expected server-generated UUID for invalid input %q, got %q", bad, got)
			require.Equal(t, got, seenID)
		}
	})
}

func TestTrustedRealIP(t *testing.T) {
	t.Setenv("GEO_TRUSTED_PROXIES", "127.0.0.1/32,10.0.0.0/8")

	var gotRemote string
	h := middleware.TrustedRealIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRemote = r.RemoteAddr
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("ignores_xff_from_untrusted_peer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "198.51.100.77:54321"
		req.Header.Set("X-Forwarded-For", "203.0.113.9")
		req.Header.Set("X-Real-IP", "203.0.113.10")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, "198.51.100.77:54321", gotRemote)
	})

	t.Run("honors_xff_from_trusted_cidr", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "10.1.2.3:12345"
		req.Header.Set("X-Forwarded-For", "203.0.113.42, 10.0.0.5")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, "203.0.113.42", gotRemote)
	})

	t.Run("honors_x_real_ip_from_trusted_loopback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "127.0.0.1:4444"
		req.Header.Set("X-Real-IP", "192.0.2.55")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, "192.0.2.55", gotRemote)
	})
}

func TestRecoveryLimiterReturns429OnSixthFailure(t *testing.T) {
	limiter := middleware.DefaultRecoveryLimiter()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := "ip:" + middleware.ClientIP(r)
		if ok, retryAfter := limiter.Check(key); !ok {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"code": "rate_limited", "message": "too_many_recovery_attempts"},
			})
			return
		}
		limiter.RecordFailure(key)
		w.WriteHeader(http.StatusUnauthorized)
	})

	for i := 1; i <= 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/recovery", nil)
		req.RemoteAddr = "203.0.113.99:40000"
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		require.Equal(t, http.StatusUnauthorized, rr.Code, "attempt %d should fail with 401", i)
	}

	req6 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/recovery", nil)
	req6.RemoteAddr = "203.0.113.99:40000"
	rr6 := httptest.NewRecorder()
	handler.ServeHTTP(rr6, req6)
	require.Equal(t, http.StatusTooManyRequests, rr6.Code)
	require.NotEmpty(t, rr6.Header().Get("Retry-After"))
	require.Contains(t, rr6.Body.String(), "rate_limited")
	require.Contains(t, rr6.Body.String(), "too_many_recovery_attempts")
}

type dbDownStore struct {
	*auth.MemoryStore
}

func (dbDownStore) GetSessionByTokenHash(context.Context, []byte) (*auth.Session, error) {
	return nil, auth.ErrDBUnavailable
}

func TestSessionMiddlewareDatabaseOutageIs503(t *testing.T) {
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")
	svc := &auth.Service{
		Store:      dbDownStore{MemoryStore: auth.NewMemoryStore()},
		CookieName: "geo_session",
	}
	called := false
	h := middleware.Session(svc)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))

	public := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	public.AddCookie(&http.Cookie{Name: "geo_session", Value: "live-token"})
	publicRR := httptest.NewRecorder()
	h.ServeHTTP(publicRR, public)
	require.True(t, called, "a public route still runs when the session store is down")
	require.Equal(t, http.StatusOK, publicRR.Code)

	called = false
	protected := middleware.Session(svc)(middleware.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: "geo_session", Value: "live-token"})
	rr := httptest.NewRecorder()
	protected.ServeHTTP(rr, req)
	require.False(t, called)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Contains(t, rr.Body.String(), "database_unavailable")

	called = false
	plain := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	plainRR := httptest.NewRecorder()
	h.ServeHTTP(plainRR, plain)
	require.True(t, called)
	require.Equal(t, http.StatusOK, plainRR.Code)
}

func TestLogoutKeepsCookieWhenSessionStoreIsDown(t *testing.T) {
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")
	svc := &auth.Service{
		Store:      dbDownStore{MemoryStore: auth.NewMemoryStore()},
		CookieName: "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: svc.Store}
	h := middleware.Session(svc)(http.HandlerFunc(api.Logout))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: "geo_session", Value: "live-token"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Contains(t, rr.Body.String(), "database_unavailable")
	for _, c := range rr.Result().Cookies() {
		require.NotContains(t, c.Name, "geo_session")
	}
}

type revokeDownStore struct {
	*auth.MemoryStore
}

func (revokeDownStore) GetSessionByTokenHash(context.Context, []byte) (*auth.Session, error) {
	exp := time.Now().Add(time.Hour)
	return &auth.Session{ID: "sess-1", OwnerID: "owner-1", ExpiresAt: exp}, nil
}

func (revokeDownStore) RevokeSession(context.Context, string) error {
	return errors.New("conn closed")
}

func TestLogoutRevokeDatabaseFailureIs503(t *testing.T) {
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")
	svc := &auth.Service{
		Store:      revokeDownStore{MemoryStore: auth.NewMemoryStore()},
		CookieName: "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: svc.Store}
	h := middleware.Session(svc)(http.HandlerFunc(api.Logout))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: "geo_session", Value: "live-token"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	require.Contains(t, rr.Body.String(), "database_unavailable")
	for _, c := range rr.Result().Cookies() {
		require.NotContains(t, c.Name, "geo_session")
	}
}

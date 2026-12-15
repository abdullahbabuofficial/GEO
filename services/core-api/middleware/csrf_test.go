package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCSRFCookieAuthenticatedMutations(t *testing.T) {
	h := CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	post := func(contentType string, cookies []*http.Cookie, header string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"x"}`))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if header != "" {
			req.Header.Set("X-CSRF-Token", header)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr.Code
	}

	session := &http.Cookie{Name: "geo_session", Value: "sess"}
	csrf := &http.Cookie{Name: "geo_csrf", Value: "tok-1"}

	if got := post("application/json", []*http.Cookie{session}, ""); got != http.StatusForbidden {
		t.Fatalf("missing csrf with session: %d", got)
	}
	if got := post("application/x-www-form-urlencoded", []*http.Cookie{session, csrf}, ""); got != http.StatusForbidden {
		t.Fatalf("form post without header: %d", got)
	}
	if got := post("application/json", []*http.Cookie{session, csrf}, "other"); got != http.StatusForbidden {
		t.Fatalf("mismatch: %d", got)
	}
	if got := post("application/json", []*http.Cookie{session, csrf}, "tok-1"); got != http.StatusNoContent {
		t.Fatalf("match: %d", got)
	}
	// Double-submit tokens are not single-use; a replay of the current pair is allowed.
	if got := post("text/plain", []*http.Cookie{session, csrf}, "tok-1"); got != http.StatusNoContent {
		t.Fatalf("replay of matching token: %d", got)
	}
	// No session and no csrf cookie: non-browser clients (setup/login) stay open.
	if got := post("application/json", nil, ""); got != http.StatusNoContent {
		t.Fatalf("anonymous mutation: %d", got)
	}
}

func TestSessionCookieFlags(t *testing.T) {
	t.Setenv("GEO_ENV", "production")
	t.Setenv("GEO_COOKIE_SECURE", "")
	rr := httptest.NewRecorder()
	SetSessionCookie(rr, "geo_session", "tok", time.Now().Add(time.Hour))
	c := rr.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("prod cookie=%+v", c)
	}

	t.Setenv("GEO_ENV", "development")
	rr = httptest.NewRecorder()
	SetSessionCookie(rr, "geo_session", "tok", time.Now().Add(time.Hour))
	c = rr.Result().Cookies()[0]
	if !c.HttpOnly || c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("dev cookie=%+v", c)
	}
}

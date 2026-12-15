package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
)

type ctxKey string

const (
	RequestIDKey ctxKey = "request_id"
	SessionKey   ctxKey = "session"
	CSRFKey      ctxKey = "csrf"
)

// RequestID injects/propagates X-Request-ID.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), RequestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// SecurityHeaders sets baseline hardening headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "geolocation=()")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// NoStore sets Cache-Control: no-store (for location routes).
func NoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

// CSRF is a double-submit cookie. Cookie-authenticated mutations and any
// mutating request that already carries the CSRF cookie must present a
// matching X-CSRF-Token (or X-CSRF). A matching pair may be replayed for the
// life of the cookie; a missing or mismatched token is rejected for every
// content type. Requests with no session cookie and no CSRF cookie stay
// open for non-browser clients (setup, login, recovery).
func CSRF(next http.Handler) http.Handler {
	cookieName := os.Getenv("CSRF_COOKIE_NAME")
	if cookieName == "" {
		cookieName = "geo_csrf"
	}
	sessionName := os.Getenv("SESSION_COOKIE_NAME")
	if sessionName == "" {
		sessionName = "geo_session"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		token := ""
		if err == nil {
			token = c.Value
		}
		if token == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions) {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			token = hex.EncodeToString(b)
			http.SetCookie(w, &http.Cookie{
				Name:     cookieName,
				Value:    token,
				Path:     "/",
				HttpOnly: false,
				SameSite: http.SameSiteLaxMode,
				Secure:   cookieSecure(),
				Expires:  time.Now().Add(24 * time.Hour),
			})
		}
		if isMutating(r.Method) {
			sessionCookie, serr := r.Cookie(sessionName)
			sessionPresent := serr == nil && sessionCookie.Value != ""
			csrfPresent := c != nil && token != ""
			if sessionPresent || csrfPresent {
				hdr := r.Header.Get("X-CSRF-Token")
				if hdr == "" {
					hdr = r.Header.Get("X-CSRF")
				}
				if !csrfPresent || hdr == "" {
					rejectCSRF(w, "csrf_required")
					return
				}
				if hdr != token {
					rejectCSRF(w, "csrf_mismatch")
					return
				}
			}
		}
		ctx := context.WithValue(r.Context(), CSRFKey, token)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func rejectCSRF(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(`{"error":{"code":"` + code + `","message":"` + code + `"}}`))
}

func isMutating(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// Session loads the owner session from the HTTP-only cookie into context.
func Session(svc *auth.Service) func(http.Handler) http.Handler {
	cookieName := svc.CookieName
	if cookieName == "" {
		cookieName = "geo_session"
		if v := os.Getenv("SESSION_COOKIE_NAME"); v != "" {
			cookieName = v
		}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(cookieName)
			if err == nil && c.Value != "" {
				if sess, err := svc.ResolveSession(r.Context(), c.Value); err == nil {
					ctx := context.WithValue(r.Context(), SessionKey, sess)
					r = r.WithContext(ctx)
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAuth rejects unauthenticated requests.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if SessionFrom(r.Context()) == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireStepUp rejects when admin step-up is missing.
func RequireStepUp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := SessionFrom(r.Context())
		if sess == nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
			return
		}
		if err := auth.RequireStepUp(sess); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"step_up_required","message":"Fresh FIDO2 step-up required"}}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SessionFrom extracts the session from context.
func SessionFrom(ctx context.Context) *auth.Session {
	v, _ := ctx.Value(SessionKey).(*auth.Session)
	return v
}

// RequestIDFrom extracts the request id.
func RequestIDFrom(ctx context.Context) string {
	v, _ := ctx.Value(RequestIDKey).(string)
	return v
}

// cookieSecure reports whether Set-Cookie should include Secure.
// True when GEO_ENV=production/prod or GEO_COOKIE_SECURE=true; false only in development.
func cookieSecure() bool {
	if v := strings.TrimSpace(os.Getenv("GEO_COOKIE_SECURE")); v != "" {
		switch strings.ToLower(v) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
	}
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}

// SetSessionCookie writes the HTTP-only session cookie.
func SetSessionCookie(w http.ResponseWriter, name, token string, expires time.Time) {
	if name == "" {
		name = "geo_session"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   cookieSecure(),
		Expires:  expires,
	})
}

// ClearSessionCookie removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter, name string) {
	if name == "" {
		name = "geo_session"
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

package middleware

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
)

type ctxKey string

const (
	RequestIDKey ctxKey = "request_id"
	SessionKey   ctxKey = "session"
	CSRFKey      ctxKey = "csrf"
)

const hostCookiePrefix = "__Host-"

var validRequestIDPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{8,64}$`)

var defaultTrustedProxyCIDRs = []string{"127.0.0.1/32", "::1/128"}

// RequestID generates a server-side UUID by default and only echoes an inbound
// X-Request-ID if it strictly matches ^[a-zA-Z0-9._-]{8,64}$.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !validRequestIDPattern.MatchString(id) {
			id = uuid.NewString()
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), RequestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// TrustedRealIP honors X-Forwarded-For / X-Real-IP only when r.RemoteAddr is a
// configured proxy: an address in GEO_TRUSTED_PROXIES, or the current address
// of a name in GEO_TRUSTED_PROXY_HOSTS (and of any non-CIDR name in
// GEO_TRUSTED_PROXIES). Defaults to loopback when both are unset. An
// unresolvable proxy name adds no addresses. Each resolved address is a host
// route, never a range. A spoofed leftmost XFF hop is ignored.
func TrustedRealIP(next http.Handler) http.Handler {
	set := newTrustedProxySet(os.Getenv("GEO_TRUSTED_PROXIES"), os.Getenv("GEO_TRUSTED_PROXY_HOSTS"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		applyTrustedRealIP(r, set.current())
		next.ServeHTTP(w, r)
	})
}

// NewTrustedRealIP builds a TrustedRealIP middleware using an explicit list of CIDRs/IPs.
func NewTrustedRealIP(cidrs []string) func(http.Handler) http.Handler {
	nets := parseCIDRs(cidrs)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			applyTrustedRealIP(r, nets)
			next.ServeHTTP(w, r)
		})
	}
}

func parseTrustedProxyEnv(raw string) []*net.IPNet {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return parseCIDRs(defaultTrustedProxyCIDRs)
	}
	parts := strings.Split(raw, ",")
	cidrs := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			cidrs = append(cidrs, p)
		}
	}
	if len(cidrs) == 0 {
		return parseCIDRs(defaultTrustedProxyCIDRs)
	}
	return parseCIDRs(cidrs)
}

func parseCIDRs(entries []string) []*net.IPNet {
	out := make([]*net.IPNet, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, ipNet, err := net.ParseCIDR(entry); err == nil {
				out = append(out, ipNet)
			}
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			bits := 128
			if v4 := ip.To4(); v4 != nil {
				ip = v4
				bits = 32
			}
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return out
}

func isTrustedIP(ip net.IP, nets []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func applyTrustedRealIP(r *http.Request, trusted []*net.IPNet) {
	peerIP := parseRemoteIP(r.RemoteAddr)
	if !isTrustedIP(peerIP, trusted) {
		return
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		// Walk right-to-left skipping trusted hops to find the closest untrusted client IP.
		var leftmostValid net.IP
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := net.ParseIP(strings.TrimSpace(parts[i]))
			if candidate == nil {
				continue
			}
			leftmostValid = candidate
			if !isTrustedIP(candidate, trusted) {
				r.RemoteAddr = candidate.String()
				return
			}
		}
		if leftmostValid != nil {
			r.RemoteAddr = leftmostValid.String()
			return
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if candidate := net.ParseIP(xri); candidate != nil {
			r.RemoteAddr = candidate.String()
		}
	}
}

func parseRemoteIP(remoteAddr string) net.IP {
	remoteAddr = strings.TrimSpace(remoteAddr)
	if remoteAddr == "" {
		return nil
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return net.ParseIP(strings.TrimSpace(host))
	}
	return net.ParseIP(strings.Trim(remoteAddr, "[]"))
}

// ClientIP returns the parsed client IP from r.RemoteAddr (or "unknown").
func ClientIP(r *http.Request) string {
	if ip := parseRemoteIP(r.RemoteAddr); ip != nil {
		return ip.String()
	}
	if s := strings.TrimSpace(r.RemoteAddr); s != "" {
		return s
	}
	return "unknown"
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

func baseCookieName(name, fallback string) string {
	n := strings.TrimSpace(name)
	if n == "" {
		n = fallback
	}
	return strings.TrimPrefix(n, hostCookiePrefix)
}

// ActiveCookieName returns the __Host- prefixed name when Secure cookies are active,
// or the unprefixed name in HTTP development mode.
func ActiveCookieName(base string) string {
	clean := baseCookieName(base, "geo_session")
	if cookieSecure() {
		return hostCookiePrefix + clean
	}
	return clean
}

// readCookieWithHostFallback reads __Host-<base> first, falling back to <base>.
func readCookieWithHostFallback(r *http.Request, base string) (*http.Cookie, bool) {
	clean := baseCookieName(base, "")
	if clean == "" {
		return nil, false
	}
	if c, err := r.Cookie(hostCookiePrefix + clean); err == nil && c != nil {
		return c, true
	}
	if c, err := r.Cookie(clean); err == nil && c != nil {
		return c, true
	}
	return nil, false
}

// CSRF enforces double-submit cookie verification for ALL mutating HTTP methods
// whenever the CSRF cookie (__Host-geo_csrf or geo_csrf) is present, regardless
// of Content-Type.
func CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := baseCookieName(os.Getenv("CSRF_COOKIE_NAME"), "geo_csrf")
		c, present := readCookieWithHostFallback(r, base)
		token := ""
		if present {
			token = c.Value
		}

		if token == "" && (r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions) {
			b := make([]byte, 16)
			_, _ = rand.Read(b)
			token = hex.EncodeToString(b)
			secure := cookieSecure()
			name := base
			if secure {
				name = hostCookiePrefix + base
			}
			http.SetCookie(w, &http.Cookie{
				Name:     name,
				Value:    token,
				Path:     "/",
				Domain:   "",
				HttpOnly: false,
				SameSite: http.SameSiteLaxMode,
				Secure:   secure,
				Expires:  time.Now().UTC().Add(24 * time.Hour),
			})
		}

		if isMutating(r.Method) {
			if strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "cross-site") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":"csrf_required","message":"cross-site mutation rejected"}}`))
				return
			}
			if present {
				hdr := r.Header.Get("X-CSRF-Token")
				if hdr == "" {
					hdr = r.Header.Get("X-CSRF")
				}
				if token == "" || hdr == "" || subtle.ConstantTimeCompare([]byte(hdr), []byte(token)) != 1 {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"error":{"code":"csrf_required","message":"valid X-CSRF-Token header required"}}`))
					return
				}
			} else if strings.TrimSpace(r.Header.Get("Origin")) != "" {
				// Without a CSRF cookie, reject browser-origin simple requests (e.g. text/plain or form POST)
				// that bypass CORS preflight and SameSite=Lax cookies.
				ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
				if !strings.HasPrefix(ct, "application/json") {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					_, _ = w.Write([]byte(`{"error":{"code":"csrf_required","message":"application/json or CSRF token required for browser mutations"}}`))
					return
				}
			}
		}

		ctx := context.WithValue(r.Context(), CSRFKey, token)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isMutating(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// Session loads the owner session from the HTTP-only cookie (__Host-geo_session
// first, falling back to geo_session) into context.
func Session(svc *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			base := svc.CookieName
			if base == "" {
				base = os.Getenv("SESSION_COOKIE_NAME")
			}
			base = baseCookieName(base, "geo_session")
			if c, ok := readCookieWithHostFallback(r, base); ok && c.Value != "" {
				sess, err := svc.ResolveSession(r.Context(), c.Value)
				if errors.Is(err, auth.ErrDBUnavailable) {
					// Remember the outage for routes that require a session.
					// Public routes still run; a cookie must not turn /healthz into 503.
					r = r.WithContext(context.WithValue(r.Context(), sessionUnavailableKey, err))
				} else if err == nil {
					r = r.WithContext(context.WithValue(r.Context(), SessionKey, sess))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

const sessionUnavailableKey ctxKey = "session_unavailable"

// SessionUnavailable reports that a presented session cookie could not be
// resolved because the database is down.
func SessionUnavailable(ctx context.Context) bool {
	_, ok := ctx.Value(sessionUnavailableKey).(error)
	return ok
}

// RequireAuth rejects unauthenticated requests. A database outage during
// session lookup is 503, not 401.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if SessionUnavailable(r.Context()) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"service_unavailable","message":"database_unavailable"}}`))
			return
		}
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
		if SessionUnavailable(r.Context()) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"code":"service_unavailable","message":"database_unavailable"}}`))
			return
		}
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

// cookieSecure reports whether Set-Cookie should include Secure (and __Host- prefix).
// True when GEO_COOKIE_SECURE=true, GEO_ENV=production/prod, or HTTPS public URL.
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
	if env == "production" || env == "prod" {
		return true
	}
	for _, k := range []string{"GEO_PUBLIC_URL", "PUBLIC_URL"} {
		if u := strings.ToLower(strings.TrimSpace(os.Getenv(k))); strings.HasPrefix(u, "https://") {
			return true
		}
	}
	return false
}

// SetSessionCookie writes the HTTP-only session cookie using __Host- prefix when Secure is active.
func SetSessionCookie(w http.ResponseWriter, name, token string, expires time.Time) {
	base := baseCookieName(name, "geo_session")
	secure := cookieSecure()
	cookieName := base
	if secure {
		cookieName = hostCookiePrefix + base
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		Domain:   "",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		Expires:  expires,
	})
}

// ClearSessionCookie removes both __Host- prefixed and unprefixed session cookies.
func ClearSessionCookie(w http.ResponseWriter, name string) {
	base := baseCookieName(name, "geo_session")
	http.SetCookie(w, &http.Cookie{
		Name:     hostCookiePrefix + base,
		Value:    "",
		Path:     "/",
		Domain:   "",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     base,
		Value:    "",
		Path:     "/",
		Domain:   "",
		HttpOnly: true,
		Secure:   cookieSecure(),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

// RecoveryLimiter throttles failed recovery-code attempts per client/session key
// over a sliding time window (default: 5 failed attempts per 15 minutes).
type RecoveryLimiter struct {
	mu          sync.Mutex
	maxFailures int
	window      time.Duration
	now         func() time.Time
	attempts    map[string][]time.Time
}

// NewRecoveryLimiter creates a RecoveryLimiter with explicit thresholds.
func NewRecoveryLimiter(maxFailures int, window time.Duration) *RecoveryLimiter {
	if maxFailures <= 0 {
		maxFailures = 5
	}
	if window <= 0 {
		window = 15 * time.Minute
	}
	return &RecoveryLimiter{
		maxFailures: maxFailures,
		window:      window,
		now:         func() time.Time { return time.Now().UTC() },
		attempts:    make(map[string][]time.Time),
	}
}

// DefaultRecoveryLimiter returns the ASVS-hardened default (5 failed attempts / 15 min).
func DefaultRecoveryLimiter() *RecoveryLimiter {
	return NewRecoveryLimiter(5, 15*time.Minute)
}

// Check reports whether the key is currently permitted to attempt recovery.
// When denied, retryAfter indicates how long until the oldest failure expires.
func (l *RecoveryLimiter) Check(key string) (allowed bool, retryAfter time.Duration) {
	if l == nil || key == "" {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	kept := l.pruneLocked(key, now)
	if len(kept) >= l.maxFailures {
		rem := kept[0].Add(l.window).Sub(now)
		if rem < time.Second {
			rem = time.Second
		}
		return false, rem
	}
	return true, 0
}

// RecordFailure records one failed recovery attempt for key and reports whether
// the caller is still within the failure budget.
func (l *RecoveryLimiter) RecordFailure(key string) (allowed bool, retryAfter time.Duration) {
	if l == nil || key == "" {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	kept := l.pruneLocked(key, now)
	kept = append(kept, now)
	l.attempts[key] = kept

	if len(kept) > l.maxFailures {
		rem := kept[0].Add(l.window).Sub(now)
		if rem < time.Second {
			rem = time.Second
		}
		return false, rem
	}
	return true, 0
}

// Reset clears failure history for key after a successful recovery.
func (l *RecoveryLimiter) Reset(key string) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

func (l *RecoveryLimiter) pruneLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	list := l.attempts[key]
	if len(list) == 0 {
		return nil
	}
	idx := 0
	for idx < len(list) && !list[idx].After(cutoff) {
		idx++
	}
	if idx == len(list) {
		delete(l.attempts, key)
		return nil
	}
	if idx > 0 {
		kept := append([]time.Time(nil), list[idx:]...)
		l.attempts[key] = kept
		return kept
	}
	return list
}

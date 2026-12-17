package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
)

var (
	errMissingCredentials = errors.New("missing device credentials")
	errInvalidSignature   = errors.New("invalid device signature")
	errExpiredSession     = errors.New("device session expired")
	errDeviceRevoked      = errors.New("device revoked")
	errDeviceNotActive    = errors.New("device not active")
	errUnauthorizedLive   = errors.New("live client unauthorized")
)

const (
	sessionCookieHost = "__Host-geo_session"
	sessionCookieDev  = "geo_session"
)

// FlexTimestamp unmarshals a JSON timestamp that may be an integer (Unix seconds)
// or a string (Unix seconds or RFC3339).
type FlexTimestamp string

func (f *FlexTimestamp) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = ""
		return nil
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = FlexTimestamp(strings.TrimSpace(s))
		return nil
	}
	*f = FlexTimestamp(trimmed)
	return nil
}

// DeviceRecord is the minimal enrolled device metadata required by ingest-gateway.
type DeviceRecord struct {
	ID           string
	OwnerID      string
	Status       string // auth.DeviceActive, auth.DevicePending, auth.DeviceRevoked
	IngestSecret []byte
	FromStore    bool
}

// DeviceLookup resolves enrolled device credentials and status.
type DeviceLookup interface {
	GetDeviceRecord(ctx context.Context, deviceID string) (*DeviceRecord, error)
}

// AuthStoreDeviceLookup adapts auth.Store (PostgresStore or MemoryStore) to DeviceLookup.
type AuthStoreDeviceLookup struct {
	Store auth.Store
}

func (l *AuthStoreDeviceLookup) GetDeviceRecord(ctx context.Context, deviceID string) (*DeviceRecord, error) {
	if l == nil || l.Store == nil {
		return nil, auth.ErrNotFound
	}
	d, err := l.Store.GetDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	return &DeviceRecord{
		ID:           d.ID,
		OwnerID:      d.OwnerID,
		Status:       d.Status,
		IngestSecret: append([]byte(nil), d.IngestSecret...),
		FromStore:    true,
	}, nil
}

// DeviceAuth validates device WebSocket handshakes and per-frame HMAC signatures.
type DeviceAuth struct {
	// Secrets maps device_id -> shared secret (static dev/test fallback).
	Secrets map[string]string
	// Lookup resolves enrolled devices from Postgres / auth.Store.
	Lookup DeviceLookup
	// RequireFrameSignature enforces per-frame HMAC verification on all coordinate frames.
	// Also automatically enforced in production and whenever a device has an enrolled IngestSecret.
	RequireFrameSignature bool
	// MaxSkew is allowed clock skew for signed timestamps.
	MaxSkew time.Duration
	now     func() time.Time
}

// NewDeviceAuth builds a device authenticator with optional static secrets.
func NewDeviceAuth(secrets map[string]string) *DeviceAuth {
	if secrets == nil {
		secrets = map[string]string{}
	}
	return &DeviceAuth{
		Secrets:               secrets,
		RequireFrameSignature: isProductionEnv(),
		MaxSkew:               5 * time.Minute,
		now:                   time.Now,
	}
}

// DeviceClaims are validated identity attributes for a telemetry socket.
type DeviceClaims struct {
	DeviceID     string
	OwnerID      string
	SessionID    string
	IngestSecret []byte
	FromStore    bool
}

func (a *DeviceAuth) clock() time.Time {
	if a != nil && a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a *DeviceAuth) skew() time.Duration {
	if a != nil && a.MaxSkew > 0 {
		return a.MaxSkew
	}
	return 5 * time.Minute
}

// ResolveDevice looks up a device via Lookup (if configured) or static Secrets,
// rejecting revoked or non-active devices.
func (a *DeviceAuth) ResolveDevice(ctx context.Context, deviceID string) (*DeviceRecord, error) {
	if a == nil {
		return nil, errMissingCredentials
	}
	deviceID = strings.TrimSpace(deviceID)
	if deviceID == "" {
		return nil, errMissingCredentials
	}
	if a.Lookup != nil {
		rec, err := a.Lookup.GetDeviceRecord(ctx, deviceID)
		if err == nil && rec != nil {
			if rec.Status == auth.DeviceRevoked {
				return rec, errDeviceRevoked
			}
			if rec.Status != "" && rec.Status != auth.DeviceActive {
				return rec, errDeviceNotActive
			}
			return rec, nil
		}
		if err != nil && !errors.Is(err, auth.ErrNotFound) {
			return nil, err
		}
	}
	if secret, ok := a.Secrets[deviceID]; ok && secret != "" {
		return &DeviceRecord{
			ID:           deviceID,
			Status:       auth.DeviceActive,
			IngestSecret: []byte(secret),
			FromStore:    false,
		}, nil
	}
	return nil, errInvalidSignature
}

// candidateSecrets returns the acceptable HMAC key byte slices for rec.
// Enrolled devices receive EncodeB64(IngestSecret) on confirmation while Postgres
// stores raw IngestSecret bytes; accepting either representation binds strictly to
// the same 256-bit secret.
func candidateSecrets(rec *DeviceRecord) [][]byte {
	if rec == nil || len(rec.IngestSecret) == 0 {
		return nil
	}
	keys := [][]byte{rec.IngestSecret}
	if rec.FromStore {
		b64 := []byte(auth.EncodeB64(rec.IngestSecret))
		keys = append(keys, b64)
	}
	return keys
}

func (a *DeviceAuth) verifyTimestampSkew(ts string) error {
	ts = strings.TrimSpace(ts)
	if ts == "" {
		return errInvalidSignature
	}
	var at time.Time
	if unix, err := strconv.ParseInt(ts, 10, 64); err == nil {
		at = time.Unix(unix, 0)
	} else if parsed, err := time.Parse(time.RFC3339Nano, ts); err == nil {
		at = parsed
	} else if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
		at = parsed
	} else {
		return errInvalidSignature
	}
	skew := a.skew()
	now := a.clock()
	if at.Before(now.Add(-skew)) || at.After(now.Add(skew)) {
		return errExpiredSession
	}
	return nil
}

// ValidateTelemetryAuth checks device_id, session_id, timestamp, and signature.
// Signature material: device_id|session_id|timestamp|body
func (a *DeviceAuth) ValidateTelemetryAuth(deviceID, sessionID, ts, signature, body string) (DeviceClaims, error) {
	return a.ValidateTelemetryAuthContext(context.Background(), deviceID, sessionID, ts, signature, body)
}

// ValidateTelemetryAuthContext resolves the device (rejecting revoked devices),
// verifies the anti-replay timestamp window, and checks the handshake HMAC.
func (a *DeviceAuth) ValidateTelemetryAuthContext(ctx context.Context, deviceID, sessionID, ts, signature, body string) (DeviceClaims, error) {
	deviceID = strings.TrimSpace(deviceID)
	sessionID = strings.TrimSpace(sessionID)
	ts = strings.TrimSpace(ts)
	signature = strings.TrimSpace(signature)
	if deviceID == "" || ts == "" || signature == "" {
		return DeviceClaims{}, errMissingCredentials
	}
	rec, err := a.ResolveDevice(ctx, deviceID)
	if err != nil {
		return DeviceClaims{}, err
	}
	keys := candidateSecrets(rec)
	if len(keys) == 0 {
		return DeviceClaims{}, errInvalidSignature
	}
	if err := a.verifyTimestampSkew(ts); err != nil {
		return DeviceClaims{}, err
	}
	sigLower := []byte(strings.ToLower(signature))
	matched := false
	for _, key := range keys {
		mac := computeDeviceMACBytes(key, deviceID, sessionID, ts, body)
		if hmac.Equal(sigLower, []byte(mac)) {
			matched = true
			break
		}
	}
	if !matched {
		return DeviceClaims{}, errInvalidSignature
	}
	return DeviceClaims{
		DeviceID:     deviceID,
		OwnerID:      rec.OwnerID,
		SessionID:    sessionID,
		IngestSecret: append([]byte(nil), rec.IngestSecret...),
		FromStore:    rec.FromStore,
	}, nil
}

// VerifyTelemetryFrame checks per-frame HMAC-SHA256 signature and timestamp replay window.
// Supports canonical `device_id|seq|lat|lon|timestamp` (from SignTelemetryFrame) as well as
// `device_id|timestamp|lat|lon`.
func (a *DeviceAuth) VerifyTelemetryFrame(rec *DeviceRecord, deviceID string, seq int64, lat, lon float64, ts, signature string) error {
	keys := candidateSecrets(rec)
	if len(keys) == 0 {
		return errInvalidSignature
	}
	signature = strings.TrimSpace(signature)
	ts = strings.TrimSpace(ts)
	if signature == "" || ts == "" {
		return errInvalidSignature
	}
	if err := a.verifyTimestampSkew(ts); err != nil {
		return err
	}

	sigLower := []byte(strings.ToLower(signature))
	latF := strconv.FormatFloat(lat, 'f', 6, 64)
	lonF := strconv.FormatFloat(lon, 'f', 6, 64)
	latG := strconv.FormatFloat(lat, 'g', -1, 64)
	lonG := strconv.FormatFloat(lon, 'g', -1, 64)

	materials := []string{
		fmt.Sprintf("%s|%d|%s|%s|%s", deviceID, seq, latF, lonF, ts),
		fmt.Sprintf("%s|%d|%s|%s|%s", deviceID, seq, latG, lonG, ts),
		fmt.Sprintf("%s|%s|%s|%s", deviceID, ts, latF, lonF),
		fmt.Sprintf("%s|%s|%s|%s", deviceID, ts, latG, lonG),
	}

	for _, key := range keys {
		for _, mat := range materials {
			h := hmac.New(sha256.New, key)
			_, _ = h.Write([]byte(mat))
			mac := hex.EncodeToString(h.Sum(nil))
			if hmac.Equal(sigLower, []byte(mac)) {
				return nil
			}
		}
	}
	return errInvalidSignature
}

func computeDeviceMACBytes(secret []byte, deviceID, sessionID, ts, body string) string {
	h := hmac.New(sha256.New, secret)
	fmt.Fprintf(h, "%s|%s|%s|%s", deviceID, sessionID, ts, body)
	return hex.EncodeToString(h.Sum(nil))
}

func computeDeviceMAC(secret, deviceID, sessionID, ts, body string) string {
	return computeDeviceMACBytes([]byte(secret), deviceID, sessionID, ts, body)
}

// SignDevicePayload produces a valid handshake HMAC-SHA256 hex signature.
func SignDevicePayload(secret, deviceID, sessionID, ts, body string) string {
	return computeDeviceMAC(secret, deviceID, sessionID, ts, body)
}

// SignTelemetryFrame produces a canonical per-frame HMAC-SHA256 hex signature
// over `device_id|seq|lat|lon|timestamp` (coordinates formatted to 6 decimal places).
func SignTelemetryFrame(secret []byte, deviceID string, seq int64, lat, lon float64, ts string) string {
	h := hmac.New(sha256.New, secret)
	fmt.Fprintf(h, "%s|%d|%s|%s|%s",
		deviceID,
		seq,
		strconv.FormatFloat(lat, 'f', 6, 64),
		strconv.FormatFloat(lon, 'f', 6, 64),
		ts,
	)
	return hex.EncodeToString(h.Sum(nil))
}

// LiveClientAuth authorizes explicit non-wildcard dev bearer tokens for /ws/v1/live
// when GEO_ENV != production. Production and browser clients use owner session cookies.
type LiveClientAuth struct {
	// Tokens maps bearer token -> allowed device id (wildcard "*" is rejected).
	Tokens map[string]string
}

// NewLiveClientAuth constructs the live-client dev bearer authenticator, stripping
// any wildcard "*" entries so wildcard access is never granted by default.
func NewLiveClientAuth(tokens map[string]string) *LiveClientAuth {
	clean := map[string]string{}
	for tok, scope := range tokens {
		tok = strings.TrimSpace(tok)
		scope = strings.TrimSpace(scope)
		if tok == "" || scope == "" || scope == "*" {
			continue
		}
		clean[tok] = scope
	}
	return &LiveClientAuth{Tokens: clean}
}

// Authorize returns the non-wildcard device scope for a dev bearer token.
// Disabled in production.
func (a *LiveClientAuth) Authorize(authorization string) (scope string, err error) {
	if a == nil || isProductionEnv() {
		return "", errUnauthorizedLive
	}
	token := extractBearerToken(authorization)
	if token == "" {
		return "", errUnauthorizedLive
	}
	scope, ok := a.Tokens[token]
	if !ok || scope == "" || scope == "*" {
		return "", errUnauthorizedLive
	}
	return scope, nil
}

func extractBearerToken(header string) string {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(header[7:])
}

// extractSessionCookie reads __Host-geo_session first, falling back to geo_session.
func extractSessionCookie(r *http.Request) string {
	if r == nil {
		return ""
	}
	for _, name := range []string{sessionCookieHost, sessionCookieDev} {
		if c, err := r.Cookie(name); err == nil && strings.TrimSpace(c.Value) != "" {
			return strings.TrimSpace(c.Value)
		}
	}
	return ""
}

// resolveOwnerSession validates an owner browser session cookie against auth.Store.
func resolveOwnerSession(ctx context.Context, r *http.Request, store auth.Store) (*auth.Session, error) {
	if store == nil {
		return nil, auth.ErrUnauthorized
	}
	raw := extractSessionCookie(r)
	if raw == "" {
		return nil, auth.ErrUnauthorized
	}
	sess, err := store.GetSessionByTokenHash(ctx, auth.HashToken(raw))
	if err != nil {
		// A missing session stays unauthorized. A database outage must not.
		if errors.Is(auth.AsUnavailable(err), auth.ErrDBUnavailable) {
			return nil, auth.ErrDBUnavailable
		}
		return nil, auth.ErrUnauthorized
	}
	if sess == nil {
		return nil, auth.ErrUnauthorized
	}
	if sess.RevokedAt != nil {
		return nil, auth.ErrUnauthorized
	}
	if !sess.ExpiresAt.After(time.Now().UTC()) {
		return nil, auth.ErrSessionExpired
	}
	return sess, nil
}

func constantTimeTokenMatch(provided, expected string) bool {
	if provided == "" || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

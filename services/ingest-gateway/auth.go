package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	errMissingCredentials = errors.New("missing device credentials")
	errInvalidSignature   = errors.New("invalid device signature")
	errExpiredSession     = errors.New("device session expired")
	errUnauthorizedLive   = errors.New("live client unauthorized")
)

// DeviceAuth is the scaffold for device session + HMAC signature checks.
type DeviceAuth struct {
	// Secrets maps device_id -> shared secret (scaffold; replace with vault/DB).
	Secrets map[string]string
	// MaxSkew is allowed clock skew for signed timestamps.
	MaxSkew time.Duration
	now     func() time.Time
}

// NewDeviceAuth builds a scaffold authenticator.
func NewDeviceAuth(secrets map[string]string) *DeviceAuth {
	if secrets == nil {
		secrets = map[string]string{}
	}
	return &DeviceAuth{
		Secrets: secrets,
		MaxSkew: 5 * time.Minute,
		now:     time.Now,
	}
}

// DeviceClaims are validated identity attributes for a telemetry socket.
type DeviceClaims struct {
	DeviceID  string
	SessionID string
}

// ValidateTelemetryAuth checks device_id, session_id, timestamp, and signature.
// Signature material: device_id|session_id|timestamp|body
func (a *DeviceAuth) ValidateTelemetryAuth(deviceID, sessionID, ts, signature, body string) (DeviceClaims, error) {
	deviceID = strings.TrimSpace(deviceID)
	sessionID = strings.TrimSpace(sessionID)
	if deviceID == "" || sessionID == "" || ts == "" || signature == "" {
		return DeviceClaims{}, errMissingCredentials
	}
	secret, ok := a.Secrets[deviceID]
	if !ok || secret == "" {
		return DeviceClaims{}, errInvalidSignature
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return DeviceClaims{}, errInvalidSignature
	}
	skew := a.MaxSkew
	if skew <= 0 {
		skew = 5 * time.Minute
	}
	at := time.Unix(unix, 0)
	now := a.now()
	if at.Before(now.Add(-skew)) || at.After(now.Add(skew)) {
		return DeviceClaims{}, errExpiredSession
	}
	mac := computeDeviceMAC(secret, deviceID, sessionID, ts, body)
	if !hmac.Equal([]byte(strings.ToLower(signature)), []byte(mac)) {
		return DeviceClaims{}, errInvalidSignature
	}
	return DeviceClaims{DeviceID: deviceID, SessionID: sessionID}, nil
}

func computeDeviceMAC(secret, deviceID, sessionID, ts, body string) string {
	h := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(h, "%s|%s|%s|%s", deviceID, sessionID, ts, body)
	return hex.EncodeToString(h.Sum(nil))
}

// SignDevicePayload is a test/helper for producing valid scaffold signatures.
func SignDevicePayload(secret, deviceID, sessionID, ts, body string) string {
	return computeDeviceMAC(secret, deviceID, sessionID, ts, body)
}

// LiveClientAuth scaffolds authorization for map live subscribers.
type LiveClientAuth struct {
	// Tokens maps bearer token -> allowed device id ("*" = all enrolled; scaffold).
	Tokens map[string]string
}

// NewLiveClientAuth constructs the live-client authenticator.
func NewLiveClientAuth(tokens map[string]string) *LiveClientAuth {
	if tokens == nil {
		tokens = map[string]string{}
	}
	return &LiveClientAuth{Tokens: tokens}
}

// Authorize returns the scope for a bearer token.
func (a *LiveClientAuth) Authorize(authorization string) (scope string, err error) {
	token := strings.TrimSpace(authorization)
	token = strings.TrimPrefix(token, "Bearer ")
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errUnauthorizedLive
	}
	scope, ok := a.Tokens[token]
	if !ok || scope == "" {
		return "", errUnauthorizedLive
	}
	return scope, nil
}

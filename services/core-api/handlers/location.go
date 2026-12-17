package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"errors"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
)

// errRedisUnavailable is a live-read failure. A missing key is not this error.
var errRedisUnavailable = errors.New("redis_unavailable")

const (
	liveKeyPrefix      = "live:device:"
	recordingKeyPrefix = "recording:device:"
)

// redisLiveSnapshot mirrors ingest-gateway LiveSnapshot JSON.
type redisLiveSnapshot struct {
	DeviceID   string   `json:"device_id"`
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	AccuracyM  *float64 `json:"accuracy_m,omitempty"`
	ObservedAt string   `json:"observed_at,omitempty"`
	UpdatedAt  string   `json:"updated_at"`
	Mocked     *bool    `json:"mocked,omitempty"`
}

func (a *API) liveTTL() time.Duration {
	if a.LiveTTL > 0 {
		return a.LiveTTL
	}
	sec, _ := strconv.Atoi(os.Getenv("LIVE_LOCATION_TTL_SECONDS"))
	if sec <= 0 {
		sec = 90
	}
	return time.Duration(sec) * time.Second
}

// LiveLocations reads Redis live:device:* keys for the owner's devices.
// When live_tracking consent is not granted, returns an empty list immediately.
func (a *API) LiveLocations(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	now := time.Now().UTC()
	granted, err := a.Store.IsConsentGranted(r.Context(), sess.OwnerID, "live_tracking")
	if err != nil {
		writeError(w, err)
		return
	}
	if !granted {
		writeJSON(w, http.StatusOK, map[string]any{
			"generated_at":    now,
			"points":          []LiveLocationPoint{},
			"locations":       []LiveLocationPoint{},
			"consent_revoked": true,
		})
		return
	}

	points, err := a.loadLivePoints(r.Context(), sess.OwnerID, now)
	if err != nil {
		writeLiveReadError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": now,
		"points":       points,
	})
}

// DeviceLocation returns live location for one owned device.
// When live_tracking consent is not granted, hides live location immediately (404).
func (a *API) DeviceLocation(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := a.Auth.GetDevice(r.Context(), sess.OwnerID, id); err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	granted, err := a.Store.IsConsentGranted(r.Context(), sess.OwnerID, "live_tracking")
	if err != nil {
		writeError(w, err)
		return
	}
	if !granted {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error":           map[string]any{"code": "consent_revoked", "message": "live_tracking consent not granted"},
			"device_id":       id,
			"live":            nil,
			"consent_revoked": true,
		})
		return
	}

	now := time.Now().UTC()
	pt, ok, err := a.loadLivePoint(r.Context(), id, now)
	if err != nil {
		writeLiveReadError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"device_id": id,
			"live":      nil,
			"stale":     true,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id": id,
		"live":      pt,
		"stale":     pt.Stale,
	})
}

func (a *API) loadLivePoints(ctx context.Context, ownerID string, now time.Time) ([]LiveLocationPoint, error) {
	if a.Store != nil {
		granted, err := a.Store.IsConsentGranted(ctx, ownerID, "live_tracking")
		if err != nil {
			return nil, err
		}
		if !granted {
			return []LiveLocationPoint{}, nil
		}
	}
	devices, err := a.Auth.ListDevices(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if a.Redis == nil {
		return []LiveLocationPoint{}, nil
	}
	out := make([]LiveLocationPoint, 0, len(devices))
	for _, d := range devices {
		if d.Status == auth.DeviceRevoked {
			continue
		}
		pt, ok, err := a.loadLivePoint(ctx, d.ID, now)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, pt)
		}
	}
	return out, nil
}

func (a *API) loadLivePoint(ctx context.Context, deviceID string, now time.Time) (LiveLocationPoint, bool, error) {
	if a.Redis == nil {
		return LiveLocationPoint{}, false, nil
	}
	raw, err := a.Redis.Get(ctx, liveKeyPrefix+deviceID).Bytes()
	if errors.Is(err, redis.Nil) {
		return LiveLocationPoint{}, false, nil
	}
	if err != nil {
		return LiveLocationPoint{}, false, errRedisUnavailable
	}
	var snap redisLiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return LiveLocationPoint{}, false, nil
	}
	ttl := a.liveTTL()
	received := now
	if snap.UpdatedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, snap.UpdatedAt); err == nil {
			received = t
		} else if t, err := time.Parse(time.RFC3339, snap.UpdatedAt); err == nil {
			received = t
		}
	}
	recorded := received
	if snap.ObservedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, snap.ObservedAt); err == nil {
			recorded = t
		} else if t, err := time.Parse(time.RFC3339, snap.ObservedAt); err == nil {
			recorded = t
		}
	}
	expires := received.Add(ttl)
	stale := !expires.After(now)
	// Also check Redis TTL when available. A transport error is an outage, not an empty point.
	if rem, err := a.Redis.TTL(ctx, liveKeyPrefix+deviceID).Result(); err != nil {
		if !errors.Is(err, redis.Nil) {
			return LiveLocationPoint{}, false, errRedisUnavailable
		}
	} else if rem > 0 {
		expires = now.Add(rem)
		stale = false
	}
	id := snap.DeviceID
	if id == "" {
		id = deviceID
	}
	return LiveLocationPoint{
		DeviceID:   id,
		RecordedAt: recorded.UTC(),
		ReceivedAt: received.UTC(),
		Latitude:   snap.Lat,
		Longitude:  snap.Lon,
		AccuracyM:  snap.AccuracyM,
		Stale:      stale,
		ExpiresAt:  expires.UTC(),
		Mocked:     snap.Mocked,
	}, true, nil
}

func writeLiveReadError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if errors.Is(err, errRedisUnavailable) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": map[string]any{"code": "service_unavailable", "message": "redis_unavailable"},
		})
		return
	}
	writeError(w, err)
}

// PingRedis is a small helper for readiness / admin probes.
func PingRedis(ctx context.Context, client *redis.Client) error {
	if client == nil {
		return nil
	}
	return client.Ping(ctx).Err()
}

// ParseRedisURL builds a redis client from REDIS_URL; returns nil when unset/invalid.
func ParseRedisURL(raw string) *redis.Client {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	opt, err := redis.ParseURL(raw)
	if err != nil {
		return nil
	}
	return redis.NewClient(opt)
}

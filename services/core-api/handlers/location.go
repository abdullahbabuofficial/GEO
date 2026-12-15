package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
)

const liveKeyPrefix = "live:device:"

// redisLiveSnapshot mirrors ingest-gateway LiveSnapshot JSON.
type redisLiveSnapshot struct {
	DeviceID   string   `json:"device_id"`
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	AccuracyM  *float64 `json:"accuracy_m,omitempty"`
	ObservedAt string   `json:"observed_at,omitempty"`
	UpdatedAt  string   `json:"updated_at"`
	Mocked     *bool    `json:"mocked,omitempty"`
	Simulated  bool     `json:"simulated,omitempty"`
	DataLabel  string   `json:"data_label,omitempty"`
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
// If Redis is unavailable, returns an empty list (not an error).
func (a *API) LiveLocations(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")

	now := time.Now().UTC()
	points := a.loadLivePoints(r.Context(), sess.OwnerID, now)
	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": now,
		"points":       points,
	})
}

// DeviceLocation returns live location for one owned device.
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
	now := time.Now().UTC()
	pt, ok := a.loadLivePoint(r.Context(), id, now)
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

func (a *API) loadLivePoints(ctx context.Context, ownerID string, now time.Time) []LiveLocationPoint {
	devices, err := a.Auth.ListDevices(ctx, ownerID)
	if err != nil || a.Redis == nil {
		return []LiveLocationPoint{}
	}
	out := make([]LiveLocationPoint, 0, len(devices))
	for _, d := range devices {
		if d.Status == auth.DeviceRevoked {
			continue
		}
		if pt, ok := a.loadLivePoint(ctx, d.ID, now); ok {
			out = append(out, pt)
		}
	}
	return out
}

func (a *API) loadLivePoint(ctx context.Context, deviceID string, now time.Time) (LiveLocationPoint, bool) {
	if a.Redis == nil {
		return LiveLocationPoint{}, false
	}
	raw, err := a.Redis.Get(ctx, liveKeyPrefix+deviceID).Bytes()
	if err != nil {
		// redis.Nil or connection errors → treat as empty, never 5xx for live GETs.
		return LiveLocationPoint{}, false
	}
	var snap redisLiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return LiveLocationPoint{}, false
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
	// Also check Redis TTL when available.
	if rem, err := a.Redis.TTL(ctx, liveKeyPrefix+deviceID).Result(); err == nil && rem > 0 {
		expires = now.Add(rem)
		stale = false
	}
	id := snap.DeviceID
	if id == "" {
		id = deviceID
	}
	simulated := snap.Simulated || snap.DataLabel == "simulated" || (snap.Mocked != nil && *snap.Mocked)
	label := snap.DataLabel
	if simulated && label == "" {
		label = "simulated"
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
		Simulated:  simulated,
		DataLabel:  label,
	}, true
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

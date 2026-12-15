package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// TelemetryMessage is the inbound device payload.
// Accepts contract fields (latitude/longitude/recorded_at/telemetry.point/seq/trip_id/timestamp/signature)
// and legacy lat/lon/observed_at/location aliases.
// Pointer coordinates ensure (0, 0) (Null Island) is distinguishable from missing coordinates.
type TelemetryMessage struct {
	Type           string        `json:"type"` // "telemetry.point" | "location" | "stop" | "revoke" | "ping"
	DeviceID       string        `json:"device_id"`
	DeviceID2      string        `json:"deviceId,omitempty"`
	Seq            *int64        `json:"seq,omitempty"`
	Lat            *float64      `json:"lat,omitempty"`
	Lon            *float64      `json:"lon,omitempty"`
	Latitude       *float64      `json:"latitude,omitempty"`
	Longitude      *float64      `json:"longitude,omitempty"`
	AccuracyM      *float64      `json:"accuracy_m,omitempty"`
	AccuracyM2     *float64      `json:"accuracyMeters,omitempty"`
	SpeedMPS       *float64      `json:"speed_mps,omitempty"`
	HeadingDeg     *float64      `json:"heading_deg,omitempty"`
	AltitudeM      *float64      `json:"altitude_m,omitempty"`
	ObservedAt     string        `json:"observed_at,omitempty"`
	RecordedAt     string        `json:"recorded_at,omitempty"`
	TripID         string        `json:"trip_id,omitempty"`
	IdempotencyKey string        `json:"idempotency_key,omitempty"`
	Mocked         *bool         `json:"mocked,omitempty"`
	Timestamp      FlexTimestamp `json:"timestamp,omitempty"`
	Signature      string        `json:"signature,omitempty"`
}

// TelemetryAck is sent back on the telemetry socket.
// Emits both AsyncAPI canonical fields and legacy transitional fields (UX-3).
type TelemetryAck struct {
	// Canonical AsyncAPI fields
	Type           string `json:"type"`
	Kind           string `json:"kind,omitempty"` // "live" | "trip"
	DeviceID       string `json:"device_id,omitempty"`
	Seq            int64  `json:"seq"`
	ServerTime     string `json:"server_time"`
	TripID         string `json:"trip_id,omitempty"`
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// Legacy transitional fields (deprecated, 1-release compatibility)
	OK      bool   `json:"ok"`
	Mode    string `json:"mode,omitempty"` // "volatile" | "durable" | "cleared" | "error"
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// AckMessage is kept as an alias for TelemetryAck during transition.
type AckMessage = TelemetryAck

// LiveSnapshot is the Redis-serialized volatile state (never Postgres).
// Keeps legacy lat/lon/observed_at/updated_at for core-api alongside canonical fields.
type LiveSnapshot struct {
	DeviceID   string   `json:"device_id"`
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	Latitude   float64  `json:"latitude"`
	Longitude  float64  `json:"longitude"`
	AccuracyM  *float64 `json:"accuracy_m,omitempty"`
	SpeedMPS   *float64 `json:"speed_mps,omitempty"`
	HeadingDeg *float64 `json:"heading_deg,omitempty"`
	AltitudeM  *float64 `json:"altitude_m,omitempty"`
	ObservedAt string   `json:"observed_at,omitempty"`
	RecordedAt string   `json:"recorded_at,omitempty"`
	UpdatedAt  string   `json:"updated_at"`
	ServerTime string   `json:"server_time"`
	ExpiresAt  string   `json:"expires_at"`
	Mocked     *bool    `json:"mocked,omitempty"`
}

// LiveUpdate is the fan-out message broadcast on /ws/v1/live.
// Matches contracts/schemas/LiveUpdate.json while preserving lat/lon aliases.
type LiveUpdate struct {
	Type       string   `json:"type"`  // "live.update"
	Event      string   `json:"event"` // "upsert" | "clear" | "stale"
	DeviceID   string   `json:"device_id"`
	Latitude   *float64 `json:"latitude,omitempty"`
	Longitude  *float64 `json:"longitude,omitempty"`
	Lat        *float64 `json:"lat,omitempty"`
	Lon        *float64 `json:"lon,omitempty"`
	AccuracyM  *float64 `json:"accuracy_m,omitempty"`
	SpeedMPS   *float64 `json:"speed_mps,omitempty"`
	HeadingDeg *float64 `json:"heading_deg,omitempty"`
	AltitudeM  *float64 `json:"altitude_m,omitempty"`
	RecordedAt string   `json:"recorded_at,omitempty"`
	ServerTime string   `json:"server_time"`
	ExpiresAt  string   `json:"expires_at,omitempty"`
	Stale      bool     `json:"stale,omitempty"`
	Mocked     *bool    `json:"mocked,omitempty"`
}

// LiveHello is the initial greeting frame sent immediately after /ws/v1/live auth.
type LiveHello struct {
	Type       string `json:"type"` // "live.hello"
	ServerTime string `json:"server_time"`
	TTLSeconds int    `json:"ttl_seconds"`
	OwnerID    string `json:"owner_id,omitempty"`
}

// ConsentChecker checks whether an owner has granted a processing purpose
// (such as "live_tracking" or "trip_recording").
type ConsentChecker interface {
	IsConsentGranted(ctx context.Context, ownerID, purpose string) (bool, error)
}

// Gateway owns live + durable paths, auth, consent enforcement, and geofence evaluation.
type Gateway struct {
	Live             LiveStore
	Trips            TripStore
	Recording        *RecordingRegistry
	Hub              *LiveHub
	DeviceAuth       *DeviceAuth
	LiveAuth         *LiveClientAuth
	AuthStore        auth.Store
	Consent          ConsentChecker
	Geofences        *GeofenceEvaluator
	DB               *pgxpool.Pool
	Redis            *redis.Client
	AdminToken       string
	LiveTTL          time.Duration
	LiveReadTimeout  time.Duration
	LivePingInterval time.Duration
	AllowOrigins     []string // when set (or GEO_ENV=production), WS CheckOrigin is restricted
	Logger           *slog.Logger
	Metrics          *observability.Metrics
	wsUpgrader       *websocket.Upgrader
}

// HandleTelemetry processes one inbound device message without pre-bound WS claims.
func (g *Gateway) HandleTelemetry(ctx context.Context, msg TelemetryMessage) TelemetryAck {
	return g.HandleTelemetryWithClaims(ctx, msg, nil)
}

// HandleTelemetryWithClaims processes one inbound device message using optional
// authenticated WebSocket handshake claims.
// Live points go only to Redis (volatile ACK). Recorded points ACK after durable Postgres commit.
// stop/revoke clears Redis immediately.
func (g *Gateway) HandleTelemetryWithClaims(ctx context.Context, msg TelemetryMessage, claims *DeviceClaims) TelemetryAck {
	msg = normalizeTelemetry(msg)
	now := time.Now().UTC()
	seqVal := int64(0)
	if msg.Seq != nil {
		seqVal = *msg.Seq
	}

	switch msg.Type {
	case "", "location", "telemetry.point":
		return g.handleLocation(ctx, msg, claims, seqVal, now)
	case "stop", "revoke":
		ownerID := ""
		if claims != nil {
			ownerID = claims.OwnerID
		}
		if ownerID == "" && g.DeviceAuth != nil && g.DeviceAuth.Lookup != nil && msg.DeviceID != "" {
			if rec, err := g.DeviceAuth.Lookup.GetDeviceRecord(ctx, msg.DeviceID); err == nil && rec != nil {
				ownerID = rec.OwnerID
			}
		}
		return g.handleClear(ctx, ownerID, msg.DeviceID, msg.Type, seqVal, now)
	case "ping":
		return TelemetryAck{
			Type:       "telemetry.ack",
			Kind:       "live",
			DeviceID:   msg.DeviceID,
			Seq:        seqVal,
			ServerTime: now.Format(time.RFC3339),
			OK:         true,
			Mode:       "volatile",
			Message:    "pong",
		}
	default:
		return errorAck(msg.DeviceID, seqVal, now, "unknown_type", "unknown telemetry message type")
	}
}

func errorAck(deviceID string, seq int64, now time.Time, errCode, message string) TelemetryAck {
	return TelemetryAck{
		Type:       "telemetry.ack",
		DeviceID:   deviceID,
		Seq:        seq,
		ServerTime: now.Format(time.RFC3339),
		OK:         false,
		Mode:       "error",
		Message:    message,
		Error:      errCode,
	}
}

func normalizeTelemetry(msg TelemetryMessage) TelemetryMessage {
	if msg.DeviceID == "" {
		msg.DeviceID = msg.DeviceID2
	}
	if msg.AccuracyM == nil && msg.AccuracyM2 != nil {
		msg.AccuracyM = msg.AccuracyM2
	}
	if msg.ObservedAt == "" {
		msg.ObservedAt = msg.RecordedAt
	}
	if msg.RecordedAt == "" {
		msg.RecordedAt = msg.ObservedAt
	}
	return msg
}

func extractCoordinates(msg TelemetryMessage) (lat, lon float64, present bool) {
	latPtr := msg.Latitude
	if latPtr == nil {
		latPtr = msg.Lat
	}
	lonPtr := msg.Longitude
	if lonPtr == nil {
		lonPtr = msg.Lon
	}
	if latPtr == nil || lonPtr == nil {
		return 0, 0, false
	}
	return *latPtr, *lonPtr, true
}

func validateCoordinates(lat, lon float64) bool {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
		return false
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return false
	}
	return true
}

const (
	redisIngestPointsPrefix = "metrics:ingest_points:"
	redisIngestBucketTTL    = 70 * time.Minute
)

func (g *Gateway) recordPointMetric(kind, result string) {
	if g.Metrics != nil {
		g.Metrics.IngestPointsTotal.WithLabelValues(g.Metrics.Service, kind, result).Inc()
	}
	if result == "accepted" && g.Redis != nil {
		bucket := time.Now().UTC().Unix() / 60
		key := redisIngestPointsPrefix + strconv.FormatInt(bucket, 10)
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		pipe := g.Redis.Pipeline()
		pipe.Incr(ctx, key)
		pipe.Expire(ctx, key, redisIngestBucketTTL)
		_, _ = pipe.Exec(ctx)
		cancel()
	}
}

func (g *Gateway) checkConsent(ctx context.Context, ownerID, purpose string) (bool, error) {
	if g.Consent == nil {
		return true, nil
	}
	return g.Consent.IsConsentGranted(ctx, ownerID, purpose)
}

func (g *Gateway) resolveActiveTrip(ctx context.Context, ownerID, deviceID, explicitTripID string) (string, bool) {
	if g.Recording != nil {
		if id, ok := g.Recording.ActiveTripContext(ctx, deviceID); ok && id != "" {
			return id, true
		}
	}
	if g.Redis != nil {
		if raw, err := g.Redis.Get(ctx, recordingKeyPrefix+deviceID).Result(); err == nil {
			if id := parseRecordingRedisValue(raw); id != "" {
				return id, true
			}
		}
	}
	explicitTripID = strings.TrimSpace(explicitTripID)
	if explicitTripID != "" && g.Trips != nil {
		if checker, ok := g.Trips.(ActiveTripChecker); ok {
			if active, err := checker.IsTripRecording(ctx, ownerID, deviceID, explicitTripID); err == nil && active {
				return explicitTripID, true
			}
		}
	}
	return "", false
}

func (g *Gateway) handleLocation(ctx context.Context, msg TelemetryMessage, claims *DeviceClaims, seqVal int64, now time.Time) TelemetryAck {
	if msg.DeviceID == "" {
		g.recordPointMetric("live", "rejected")
		return errorAck("", seqVal, now, "missing_device_id", "device_id is required")
	}

	lat, lon, present := extractCoordinates(msg)
	if !present {
		g.recordPointMetric("live", "rejected")
		return errorAck(msg.DeviceID, seqVal, now, "missing_coordinates", "latitude and longitude are required")
	}
	if !validateCoordinates(lat, lon) {
		g.recordPointMetric("live", "rejected")
		return errorAck(msg.DeviceID, seqVal, now, "invalid_coordinates", "coordinates out of WGS84 bounds")
	}

	ownerID := ""
	if claims != nil {
		ownerID = claims.OwnerID
	}

	// Resolve device status & verify per-frame HMAC when required or provided.
	if g.DeviceAuth != nil {
		needLookup := g.DeviceAuth.Lookup != nil || g.DeviceAuth.RequireFrameSignature || strings.TrimSpace(msg.Signature) != ""
		if needLookup {
			rec, err := g.DeviceAuth.ResolveDevice(ctx, msg.DeviceID)
			if err != nil {
				g.recordPointMetric("live", "rejected")
				switch {
				case errors.Is(err, errDeviceRevoked):
					return errorAck(msg.DeviceID, seqVal, now, "device_revoked", "device is revoked")
				case errors.Is(err, errDeviceNotActive):
					return errorAck(msg.DeviceID, seqVal, now, "device_not_active", "device is not active")
				default:
					return errorAck(msg.DeviceID, seqVal, now, "unauthorized", "device authentication failed")
				}
			}
			if ownerID == "" {
				ownerID = rec.OwnerID
			}
			needFrameSig := g.DeviceAuth.RequireFrameSignature ||
				(rec.FromStore && len(rec.IngestSecret) > 0) ||
				strings.TrimSpace(msg.Signature) != ""
			if needFrameSig {
				if err := g.DeviceAuth.VerifyTelemetryFrame(rec, msg.DeviceID, seqVal, lat, lon, string(msg.Timestamp), msg.Signature); err != nil {
					g.recordPointMetric("live", "rejected")
					if errors.Is(err, errExpiredSession) {
						return errorAck(msg.DeviceID, seqVal, now, "expired_timestamp", "frame timestamp outside skew window")
					}
					return errorAck(msg.DeviceID, seqVal, now, "invalid_signature", "invalid frame signature")
				}
			}
		}
	}

	// Enforce live_tracking consent before writing to Redis, evaluating geofences, or recording.
	liveGranted, err := g.checkConsent(ctx, ownerID, "live_tracking")
	if err != nil || !liveGranted {
		g.recordPointMetric("live", "consent_denied")
		return errorAck(msg.DeviceID, seqVal, now, "consent_denied", "live_tracking consent denied")
	}

	observed := now
	if msg.ObservedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, msg.ObservedAt); err == nil {
			observed = t.UTC()
		} else if t, err := time.Parse(time.RFC3339, msg.ObservedAt); err == nil {
			observed = t.UTC()
		}
	}
	recordedAtStr := msg.ObservedAt
	if recordedAtStr == "" {
		recordedAtStr = observed.Format(time.RFC3339)
	}

	tripID, recording := g.resolveActiveTrip(ctx, ownerID, msg.DeviceID, msg.TripID)
	if recording {
		// Enforce trip_recording consent before durable write.
		tripGranted, err := g.checkConsent(ctx, ownerID, "trip_recording")
		if err != nil || !tripGranted {
			g.recordPointMetric("trip", "consent_denied")
			return errorAck(msg.DeviceID, seqVal, now, "consent_denied", "trip_recording consent denied")
		}
		if g.Trips == nil {
			g.recordPointMetric("trip", "error")
			return errorAck(msg.DeviceID, seqVal, now, "trip_persist_failed", "trip store unavailable")
		}
		point := TripPoint{
			OwnerID:        ownerID,
			DeviceID:       msg.DeviceID,
			TripID:         tripID,
			Lat:            lat,
			Lon:            lon,
			AccuracyM:      msg.AccuracyM,
			SpeedMPS:       msg.SpeedMPS,
			HeadingDeg:     msg.HeadingDeg,
			AltitudeM:      msg.AltitudeM,
			Source:         "device",
			Seq:            msg.Seq,
			IdempotencyKey: msg.IdempotencyKey,
			ObservedAt:     observed,
			ReceivedAt:     now,
		}
		// Durable Postgres Commit MUST complete before broadcasting live or sending trip ack.
		if err := g.Trips.AppendPoint(ctx, point); err != nil {
			if g.Logger != nil {
				g.Logger.Error("durable trip point persist failed", "device_id", msg.DeviceID, "trip_id", tripID, "error", err)
			}
			g.recordPointMetric("trip", "error")
			return errorAck(msg.DeviceID, seqVal, now, "trip_persist_failed", "failed to persist trip point")
		}
	}

	ttl := privacy.ClampLiveTTL(g.LiveTTL)
	expiresAt := now.Add(ttl)
	snap := LiveSnapshot{
		DeviceID:   msg.DeviceID,
		Lat:        lat,
		Lon:        lon,
		Latitude:   lat,
		Longitude:  lon,
		AccuracyM:  msg.AccuracyM,
		SpeedMPS:   msg.SpeedMPS,
		HeadingDeg: msg.HeadingDeg,
		AltitudeM:  msg.AltitudeM,
		ObservedAt: msg.ObservedAt,
		RecordedAt: recordedAtStr,
		UpdatedAt:  now.Format(time.RFC3339Nano),
		ServerTime: now.Format(time.RFC3339),
		ExpiresAt:  expiresAt.Format(time.RFC3339),
		Mocked:     msg.Mocked,
	}
	snapBytes, err := json.Marshal(snap)
	if err != nil {
		g.recordPointMetric("live", "error")
		return errorAck(msg.DeviceID, seqVal, now, "encode_failed", "failed to encode snapshot")
	}

	// Volatile live state — Redis TTL <= 90s only, never Postgres.
	if err := g.Live.Set(ctx, msg.DeviceID, snapBytes, ttl); err != nil {
		if !recording {
			g.recordPointMetric("live", "error")
			return errorAck(msg.DeviceID, seqVal, now, "live_store_failed", "failed to store live location")
		}
		if g.Logger != nil {
			g.Logger.Warn("volatile live store failed after durable trip commit", "device_id", msg.DeviceID, "error", err)
		}
	}

	latCopy, lonCopy := lat, lon
	liveUpdate := LiveUpdate{
		Type:       "live.update",
		Event:      "upsert",
		DeviceID:   msg.DeviceID,
		Latitude:   &latCopy,
		Longitude:  &lonCopy,
		Lat:        &latCopy,
		Lon:        &lonCopy,
		AccuracyM:  msg.AccuracyM,
		SpeedMPS:   msg.SpeedMPS,
		HeadingDeg: msg.HeadingDeg,
		AltitudeM:  msg.AltitudeM,
		RecordedAt: recordedAtStr,
		ServerTime: now.Format(time.RFC3339),
		ExpiresAt:  expiresAt.Format(time.RFC3339),
		Mocked:     msg.Mocked,
	}
	if updateBytes, err := json.Marshal(liveUpdate); err == nil {
		g.Hub.BroadcastToOwner(ownerID, msg.DeviceID, updateBytes)
	}

	// Evaluate active geofences only after live_tracking consent succeeded.
	if g.Geofences != nil {
		g.Geofences.Evaluate(ctx, ownerID, msg.DeviceID, geospatial.Point{Lat: lat, Lon: lon})
	}

	if recording {
		g.recordPointMetric("trip", "accepted")
		return TelemetryAck{
			Type:           "telemetry.ack",
			Kind:           "trip",
			DeviceID:       msg.DeviceID,
			Seq:            seqVal,
			ServerTime:     now.Format(time.RFC3339),
			TripID:         tripID,
			IdempotencyKey: msg.IdempotencyKey,
			OK:             true,
			Mode:           "durable",
			Message:        "recorded",
		}
	}

	g.recordPointMetric("live", "accepted")
	return TelemetryAck{
		Type:           "telemetry.ack",
		Kind:           "live",
		DeviceID:       msg.DeviceID,
		Seq:            seqVal,
		ServerTime:     now.Format(time.RFC3339),
		IdempotencyKey: msg.IdempotencyKey,
		OK:             true,
		Mode:           "volatile",
		Message:        "accepted",
	}
}

func (g *Gateway) handleClear(ctx context.Context, ownerID, deviceID, reason string, seqVal int64, now time.Time) TelemetryAck {
	if deviceID == "" {
		return errorAck("", seqVal, now, "missing_device_id", "device_id is required")
	}
	if err := g.Live.Delete(ctx, deviceID); err != nil {
		return errorAck(deviceID, seqVal, now, "clear_failed", "failed to clear live location")
	}
	if g.Recording != nil {
		g.Recording.StopWithContext(ctx, deviceID)
	}
	if g.Geofences != nil {
		g.Geofences.ClearDevice(deviceID)
	}
	notice, _ := json.Marshal(LiveUpdate{
		Type:       "live.update",
		Event:      "clear",
		DeviceID:   deviceID,
		ServerTime: now.Format(time.RFC3339),
	})
	g.Hub.BroadcastToOwner(ownerID, deviceID, notice)
	return TelemetryAck{
		Type:       "telemetry.ack",
		Kind:       "live",
		DeviceID:   deviceID,
		Seq:        seqVal,
		ServerTime: now.Format(time.RFC3339),
		OK:         true,
		Mode:       "cleared",
		Message:    fmt.Sprintf("%s_ok", reason),
	}
}

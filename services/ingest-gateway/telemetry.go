package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/gorilla/websocket"
)

// TelemetryMessage is the inbound device payload.
// Accepts contract fields (latitude/longitude/recorded_at/telemetry.point)
// and legacy lat/lon/observed_at/location aliases.
type TelemetryMessage struct {
	Type       string   `json:"type"` // "telemetry.point" | "location" | "stop" | "revoke" | "ping"
	DeviceID   string   `json:"device_id"`
	DeviceID2  string   `json:"deviceId,omitempty"`
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	Latitude   float64  `json:"latitude"`
	Longitude  float64  `json:"longitude"`
	AccuracyM  *float64 `json:"accuracy_m,omitempty"`
	AccuracyM2 *float64 `json:"accuracyMeters,omitempty"`
	ObservedAt string   `json:"observed_at,omitempty"`
	RecordedAt string   `json:"recorded_at,omitempty"`
	Mocked     *bool    `json:"mocked,omitempty"`
	Simulated  *bool    `json:"simulated,omitempty"`
}

// AckMessage is sent back on the telemetry socket.
type AckMessage struct {
	OK      bool   `json:"ok"`
	Mode    string `json:"mode,omitempty"` // "volatile" | "durable" | "cleared"
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// LiveSnapshot is the Redis-serialized volatile state (never Postgres).
type LiveSnapshot struct {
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

// Gateway owns live + durable paths.
type Gateway struct {
	Live         LiveStore
	Trips        TripStore
	Recording    *RecordingRegistry
	Hub          *LiveHub
	DeviceAuth   *DeviceAuth
	LiveAuth     *LiveClientAuth
	LiveTTL      time.Duration
	AllowOrigins []string // when set (or GEO_ENV=production), WS CheckOrigin is restricted
	wsUpgrader   *websocket.Upgrader
}

// HandleTelemetry processes one inbound device message.
// Live points go only to Redis (volatile ACK). Recorded points ACK after durable store.
// stop/revoke clears Redis immediately.
func (g *Gateway) HandleTelemetry(ctx context.Context, msg TelemetryMessage) AckMessage {
	msg = normalizeTelemetry(msg)
	switch msg.Type {
	case "", "location", "telemetry.point":
		return g.handleLocation(ctx, msg)
	case "stop", "revoke":
		return g.handleClear(ctx, msg.DeviceID, msg.Type)
	case "ping":
		return AckMessage{OK: true, Mode: "volatile", Message: "pong"}
	default:
		return AckMessage{OK: false, Error: "unknown_type"}
	}
}

func normalizeTelemetry(msg TelemetryMessage) TelemetryMessage {
	if msg.DeviceID == "" {
		msg.DeviceID = msg.DeviceID2
	}
	if msg.Lat == 0 && msg.Latitude != 0 {
		msg.Lat = msg.Latitude
	}
	if msg.Lon == 0 && msg.Longitude != 0 {
		msg.Lon = msg.Longitude
	}
	if msg.AccuracyM == nil && msg.AccuracyM2 != nil {
		msg.AccuracyM = msg.AccuracyM2
	}
	if msg.ObservedAt == "" {
		msg.ObservedAt = msg.RecordedAt
	}
	return msg
}

const maxTelemetryBytes = 64 * 1024

// parseTelemetry unmarshals and normalizes one device payload.
// Oversized bodies and invalid UTF-8 are rejected before they reach the store.
func parseTelemetry(data []byte) (TelemetryMessage, error) {
	if len(data) > maxTelemetryBytes {
		return TelemetryMessage{}, errors.New("payload_too_large")
	}
	if !utf8.Valid(data) {
		return TelemetryMessage{}, errors.New("invalid_utf8")
	}
	var msg TelemetryMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return TelemetryMessage{}, err
	}
	return normalizeTelemetry(msg), nil
}

func coordinatesOK(lat, lon float64) bool {
	if math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) {
		return false
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return false
	}
	return true
}

func validTimestamp(raw string) bool {
	if _, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return true
	}
	_, err := time.Parse(time.RFC3339, raw)
	return err == nil
}

func deviceIDOK(id string) bool {
	if id == "" || len(id) > 128 || strings.ContainsRune(id, 0) {
		return false
	}
	return utf8.ValidString(id)
}

func (g *Gateway) handleLocation(ctx context.Context, msg TelemetryMessage) AckMessage {
	if !deviceIDOK(msg.DeviceID) {
		if msg.DeviceID == "" {
			return AckMessage{OK: false, Error: "missing_device_id"}
		}
		return AckMessage{OK: false, Error: "invalid_device_id"}
	}
	if msg.Lat == 0 && msg.Lon == 0 && msg.Latitude == 0 && msg.Longitude == 0 {
		return AckMessage{OK: false, Error: "missing_coordinates"}
	}
	if !coordinatesOK(msg.Lat, msg.Lon) {
		return AckMessage{OK: false, Error: "invalid_coordinates"}
	}
	if msg.ObservedAt != "" && !validTimestamp(msg.ObservedAt) {
		return AckMessage{OK: false, Error: "bad_timestamp"}
	}
	ttl := privacy.ClampLiveTTL(g.LiveTTL)
	now := time.Now().UTC()
	simulated := (msg.Mocked != nil && *msg.Mocked) || (msg.Simulated != nil && *msg.Simulated)
	label := ""
	if simulated {
		label = "simulated"
	}
	snap := LiveSnapshot{
		DeviceID:   msg.DeviceID,
		Lat:        msg.Lat,
		Lon:        msg.Lon,
		AccuracyM:  msg.AccuracyM,
		ObservedAt: msg.ObservedAt,
		UpdatedAt:  now.Format(time.RFC3339Nano),
		Mocked:     msg.Mocked,
		Simulated:  simulated,
		DataLabel:  label,
	}
	payload, err := json.Marshal(snap)
	if err != nil {
		return AckMessage{OK: false, Error: "encode_failed"}
	}

	// Always refresh volatile live state — never Postgres.
	if err := g.Live.Set(ctx, msg.DeviceID, payload, ttl); err != nil {
		return AckMessage{OK: false, Error: "live_store_failed"}
	}
	g.Hub.Broadcast(msg.DeviceID, payload)

	tripID, recording := g.Recording.ActiveTrip(msg.DeviceID)
	if !recording {
		// Volatile-only path: ACK accept without durable write.
		return AckMessage{OK: true, Mode: "volatile", Message: "accepted"}
	}

	observed := now
	if msg.ObservedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, msg.ObservedAt); err == nil {
			observed = t
		} else if t, err := time.Parse(time.RFC3339, msg.ObservedAt); err == nil {
			observed = t
		}
	}
	point := TripPoint{
		DeviceID:   msg.DeviceID,
		TripID:     tripID,
		Lat:        msg.Lat,
		Lon:        msg.Lon,
		AccuracyM:  msg.AccuracyM,
		ObservedAt: observed,
		ReceivedAt: now,
	}
	if err := g.Trips.AppendPoint(ctx, point); err != nil {
		return AckMessage{OK: false, Error: "durable_store_failed"}
	}
	// ACK only after durable store succeeds when recording.
	return AckMessage{OK: true, Mode: "durable", Message: "recorded"}
}

func (g *Gateway) handleClear(ctx context.Context, deviceID, reason string) AckMessage {
	if !deviceIDOK(deviceID) {
		if deviceID == "" {
			return AckMessage{OK: false, Error: "missing_device_id"}
		}
		return AckMessage{OK: false, Error: "invalid_device_id"}
	}
	if err := g.Live.Delete(ctx, deviceID); err != nil {
		return AckMessage{OK: false, Error: "clear_failed"}
	}
	g.Recording.Stop(deviceID)
	notice, _ := json.Marshal(map[string]string{
		"type":      reason,
		"device_id": deviceID,
		"at":        time.Now().UTC().Format(time.RFC3339Nano),
	})
	g.Hub.Broadcast(deviceID, notice)
	return AckMessage{OK: true, Mode: "cleared", Message: fmt.Sprintf("%s_ok", reason)}
}

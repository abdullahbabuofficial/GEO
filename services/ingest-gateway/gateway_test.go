package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testGateway(t *testing.T) *Gateway {
	t.Helper()
	return &Gateway{
		Live:      NewLiveStore(nil),
		Trips:     NewMemoryTripStore(),
		Recording: NewRecordingRegistry(),
		Hub:       NewLiveHub(),
		DeviceAuth: NewDeviceAuth(map[string]string{
			"dev-1": "secret-1",
		}),
		LiveAuth: NewLiveClientAuth(map[string]string{
			"owner-token": "*",
			"dev-scoped":  "dev-1",
		}),
		LiveTTL: 90 * time.Second,
	}
}

func TestLivePathVolatileAckAndRedisKey(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "location",
		DeviceID: "dev-1",
		Lat:      51.5,
		Lon:      -0.12,
	})
	if !ack.OK || ack.Mode != "volatile" {
		t.Fatalf("ack=%+v", ack)
	}
	raw, ok, err := g.Live.Get(ctx, "dev-1")
	if err != nil || !ok {
		t.Fatalf("live get: ok=%v err=%v", ok, err)
	}
	var snap LiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Lat != 51.5 || snap.DeviceID != "dev-1" {
		t.Fatalf("snap=%+v", snap)
	}
	if pts := g.Trips.Points("any"); len(pts) != 0 {
		t.Fatalf("live-only must not hit durable store: %d", len(pts))
	}
}

func TestContractTelemetryPointFields(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:       "telemetry.point",
		DeviceID:   "dev-1",
		Latitude:   51.5,
		Longitude:  -0.12,
		RecordedAt: "2026-01-01T12:00:00Z",
	})
	if !ack.OK || ack.Mode != "volatile" {
		t.Fatalf("ack=%+v", ack)
	}
	raw, ok, err := g.Live.Get(ctx, "dev-1")
	if err != nil || !ok {
		t.Fatalf("live get: ok=%v err=%v", ok, err)
	}
	var snap LiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Lat != 51.5 || snap.Lon != -0.12 || snap.ObservedAt != "2026-01-01T12:00:00Z" {
		t.Fatalf("snap=%+v", snap)
	}
}

func TestRejectZeroCoordEmptyPayload(t *testing.T) {
	g := testGateway(t)
	ack := g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:     "telemetry.point",
		DeviceID: "dev-1",
	})
	if ack.OK || ack.Error != "missing_coordinates" {
		t.Fatalf("ack=%+v", ack)
	}
}

func TestLegacyLatLonStillAccepted(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "location",
		DeviceID: "dev-1",
		Lat:      51.5,
		Lon:      -0.12,
	})
	if !ack.OK || ack.Mode != "volatile" {
		t.Fatalf("ack=%+v", ack)
	}
	raw, ok, err := g.Live.Get(ctx, "dev-1")
	if err != nil || !ok {
		t.Fatalf("live get: ok=%v err=%v", ok, err)
	}
	var snap LiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Lat != 51.5 || snap.DeviceID != "dev-1" {
		t.Fatalf("snap=%+v", snap)
	}
	// No durable points when not recording.
	if pts := g.Trips.Points("any"); len(pts) != 0 {
		t.Fatalf("live-only must not hit durable store: %d", len(pts))
	}
}

func TestRecordedTripAcksAfterDurable(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	g.Recording.Start("dev-1", "trip-9")
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "location",
		DeviceID: "dev-1",
		Lat:      1,
		Lon:      2,
	})
	if !ack.OK || ack.Mode != "durable" {
		t.Fatalf("ack=%+v", ack)
	}
	pts := g.Trips.Points("trip-9")
	if len(pts) != 1 || pts[0].Lat != 1 {
		t.Fatalf("pts=%+v", pts)
	}
	// Live key still refreshed.
	if _, ok, _ := g.Live.Get(ctx, "dev-1"); !ok {
		t.Fatal("expected live key")
	}
}

func TestStopClearsRedisImmediately(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	_ = g.HandleTelemetry(ctx, TelemetryMessage{Type: "location", DeviceID: "dev-1", Lat: 1, Lon: 1})
	ack := g.HandleTelemetry(ctx, TelemetryMessage{Type: "stop", DeviceID: "dev-1"})
	if !ack.OK || ack.Mode != "cleared" {
		t.Fatalf("ack=%+v", ack)
	}
	if _, ok, _ := g.Live.Get(ctx, "dev-1"); ok {
		t.Fatal("live key should be gone")
	}
}

func TestRevokeClearsRedis(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	_ = g.HandleTelemetry(ctx, TelemetryMessage{Type: "location", DeviceID: "dev-1", Lat: 1, Lon: 1})
	_ = g.HandleTelemetry(ctx, TelemetryMessage{Type: "revoke", DeviceID: "dev-1"})
	if _, ok, _ := g.Live.Get(ctx, "dev-1"); ok {
		t.Fatal("expected cleared")
	}
}

func TestMemoryTTLExpiry(t *testing.T) {
	store := NewLiveStore(nil)
	store.mem.now = func() time.Time { return time.Unix(1000, 0) }
	_ = store.Set(context.Background(), "d", []byte("x"), 2*time.Second)
	store.mem.now = func() time.Time { return time.Unix(1003, 0) }
	if _, ok, _ := store.Get(context.Background(), "d"); ok {
		t.Fatal("expected TTL expiry")
	}
}

func TestDeviceAuthSignature(t *testing.T) {
	auth := NewDeviceAuth(map[string]string{"dev-1": "secret-1"})
	auth.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	ts := strconv.FormatInt(1_700_000_000, 10)
	sig := SignDevicePayload("secret-1", "dev-1", "sess", ts, "")
	if _, err := auth.ValidateTelemetryAuth("dev-1", "sess", ts, sig, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ValidateTelemetryAuth("dev-1", "sess", ts, "deadbeef", ""); err == nil {
		t.Fatal("expected bad sig")
	}
}

func TestHealthz(t *testing.T) {
	g := testGateway(t)
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc == "" {
		t.Fatal("expected cache-control")
	}
}

func TestRecordingRequiresDeviceSignature(t *testing.T) {
	g := testGateway(t)
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	resp, err := http.Post(srv.URL+"/v1/devices/dev-1/recording/start", "application/json", strings.NewReader(`{"trip_id":"trip-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unsigned start status %d", resp.StatusCode)
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	// DeviceAuth.now is time.Now by default, so a current timestamp is inside skew.
	sig := SignDevicePayload("secret-1", "dev-1", "sess", ts, "")
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/devices/dev-1/recording/start", strings.NewReader(`{"trip_id":"trip-1"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Device-Session", "sess")
	req.Header.Set("X-Device-Timestamp", ts)
	req.Header.Set("X-Device-Signature", sig)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("signed start status %d", resp.StatusCode)
	}
	if _, ok := g.Recording.ActiveTrip("dev-1"); !ok {
		t.Fatal("expected recording")
	}
}

func TestSimulatedLabelAndNoTripWithoutRecording(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	mocked := true
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type: "location", DeviceID: "dev-1", Lat: 10, Lon: 20, Mocked: &mocked,
	})
	if !ack.OK || ack.Mode != "volatile" {
		t.Fatalf("ack=%+v", ack)
	}
	if pts := g.Trips.Points("any"); len(pts) != 0 {
		t.Fatalf("stored %d points without a recording", len(pts))
	}
	raw, ok, err := g.Live.Get(ctx, "dev-1")
	if err != nil || !ok {
		t.Fatal(err)
	}
	var snap LiveSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if !snap.Simulated || snap.DataLabel != "simulated" {
		t.Fatalf("snap=%+v", snap)
	}
}

func TestLiveWSUnauthorized(t *testing.T) {
	g := testGateway(t)
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL + "/ws/v1/live")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

func f64(v float64) *float64 { return &v }
func i64(v int64) *int64     { return &v }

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
			"dev-scoped": "dev-1",
		}),
		LiveTTL: 90 * time.Second,
		Metrics: observability.NewMetrics("ingest-gateway"),
	}
}

type failingTripStore struct {
	err error
}

func (f failingTripStore) AppendPoint(_ context.Context, _ TripPoint) error { return f.err }
func (f failingTripStore) Points(_ string) []TripPoint                      { return nil }

type stubGeofenceProvider struct {
	fences []NamedGeofence
}

func (s *stubGeofenceProvider) ListActiveGeofences(_ context.Context, _ string) ([]NamedGeofence, error) {
	return s.fences, nil
}

type stubAlertRecorder struct {
	mu      sync.Mutex
	records []AlertRecord
}

func (s *stubAlertRecorder) RecordAlert(_ context.Context, alert AlertRecord) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, alert)
	return alert.ID, nil
}

func (s *stubAlertRecorder) list() []AlertRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertRecord, len(s.records))
	copy(out, s.records)
	return out
}

func seedOwnerDeviceSession(t *testing.T, store *auth.MemoryStore, ownerID, deviceID string, ingestSecret []byte, status string) (sessionToken string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	_ = store.CreateOwner(ctx, auth.Owner{
		ID:          ownerID,
		DisplayName: "Owner " + ownerID,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err := store.CreateDevice(ctx, auth.Device{
		ID:           deviceID,
		OwnerID:      ownerID,
		Label:        "Phone",
		Platform:     "android",
		Status:       status,
		IngestSecret: ingestSecret,
		CreatedAt:    now,
	}); err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	tok, hash, err := auth.NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken: %v", err)
	}
	if err := store.CreateSession(ctx, auth.Session{
		ID:        "sess-" + ownerID,
		OwnerID:   ownerID,
		TokenHash: hash,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return tok
}

func TestLivePathVolatileAckAndRedisKey(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "location",
		DeviceID: "dev-1",
		Seq:      i64(7),
		Lat:      f64(51.5),
		Lon:      f64(-0.12),
	})
	if !ack.OK || ack.Mode != "volatile" || ack.Type != "telemetry.ack" || ack.Kind != "live" || ack.Seq != 7 || ack.ServerTime == "" {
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
	if snap.Lat != 51.5 || snap.Latitude != 51.5 || snap.DeviceID != "dev-1" {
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
		Latitude:   f64(51.5),
		Longitude:  f64(-0.12),
		RecordedAt: "2026-01-01T12:00:00Z",
	})
	if !ack.OK || ack.Mode != "volatile" || ack.Kind != "live" {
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
	if ack.OK || ack.Mode != "error" || ack.Error != "missing_coordinates" {
		t.Fatalf("ack=%+v", ack)
	}
}

func TestCoordinateBoundsAndNullIsland(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()

	// (0, 0) Null Island MUST be accepted when coordinates are present (both Go struct & JSON).
	var jsonNullIsland TelemetryMessage
	if err := json.Unmarshal([]byte(`{"type":"telemetry.point","device_id":"dev-1","latitude":0,"longitude":0}`), &jsonNullIsland); err != nil {
		t.Fatalf("unmarshal null island: %v", err)
	}
	ack := g.HandleTelemetry(ctx, jsonNullIsland)
	if !ack.OK || ack.Mode != "volatile" || ack.Kind != "live" {
		t.Fatalf("expected Null Island (0,0) accepted, got ack=%+v", ack)
	}
	raw, ok, _ := g.Live.Get(ctx, "dev-1")
	if !ok {
		t.Fatal("expected Null Island live key stored")
	}
	var snap LiveSnapshot
	_ = json.Unmarshal(raw, &snap)
	if snap.Lat != 0 || snap.Lon != 0 {
		t.Fatalf("unexpected snap coords: %+v", snap)
	}

	// Extreme valid WGS84 corners accepted.
	for _, tc := range [][2]float64{{-90, -180}, {90, 180}, {0, -0.12}} {
		a := g.HandleTelemetry(ctx, TelemetryMessage{
			Type:      "telemetry.point",
			DeviceID:  "dev-1",
			Latitude:  f64(tc[0]),
			Longitude: f64(tc[1]),
		})
		if !a.OK {
			t.Fatalf("expected (%v,%v) accepted, got %+v", tc[0], tc[1], a)
		}
	}

	// Out-of-bounds and NaN/Inf MUST be rejected.
	invalid := [][2]float64{
		{91, 0},
		{-91, 0},
		{0, 181},
		{0, -181},
		{math.NaN(), 0},
		{0, math.Inf(1)},
		{math.Inf(-1), 0},
	}
	for _, tc := range invalid {
		a := g.HandleTelemetry(ctx, TelemetryMessage{
			Type:      "telemetry.point",
			DeviceID:  "dev-1",
			Latitude:  f64(tc[0]),
			Longitude: f64(tc[1]),
		})
		if a.OK || a.Error != "invalid_coordinates" {
			t.Fatalf("expected (%v,%v) rejected as invalid_coordinates, got %+v", tc[0], tc[1], a)
		}
	}

	// Partial coordinates (only latitude) MUST be rejected as missing_coordinates.
	partial := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "telemetry.point",
		DeviceID: "dev-1",
		Latitude: f64(0),
	})
	if partial.OK || partial.Error != "missing_coordinates" {
		t.Fatalf("expected partial coords rejected, got %+v", partial)
	}
}

func TestLegacyLatLonStillAccepted(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "location",
		DeviceID: "dev-1",
		Lat:      f64(51.5),
		Lon:      f64(-0.12),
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

func TestRecordedTripAcksAfterDurableAndIdempotentSeq(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	g.Recording.Start("dev-1", "trip-9")
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "telemetry.point",
		DeviceID: "dev-1",
		Seq:      i64(42),
		Lat:      f64(1),
		Lon:      f64(2),
	})
	if !ack.OK || ack.Mode != "durable" || ack.Kind != "trip" || ack.TripID != "trip-9" || ack.Seq != 42 || ack.Type != "telemetry.ack" {
		t.Fatalf("ack=%+v", ack)
	}

	// Duplicate seq must succeed idempotently without inserting a second row.
	dupAck := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:     "telemetry.point",
		DeviceID: "dev-1",
		Seq:      i64(42),
		Lat:      f64(1),
		Lon:      f64(2),
	})
	if !dupAck.OK || dupAck.Kind != "trip" || dupAck.Mode != "durable" {
		t.Fatalf("dupAck=%+v", dupAck)
	}

	pts := g.Trips.Points("trip-9")
	if len(pts) != 1 || pts[0].Lat != 1 {
		t.Fatalf("expected 1 deduplicated point, got pts=%+v", pts)
	}
	if _, ok, _ := g.Live.Get(ctx, "dev-1"); !ok {
		t.Fatal("expected live key")
	}
}

func TestTripPersistFailureNeverClaimsDurable(t *testing.T) {
	g := testGateway(t)
	g.Trips = failingTripStore{err: errors.New("db write error")}
	g.Recording.Start("dev-1", "trip-fail")

	ack := g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  "dev-1",
		Seq:       i64(1),
		Latitude:  f64(37.7749),
		Longitude: f64(-122.4194),
	})
	if ack.OK || ack.Mode != "error" || ack.Error != "trip_persist_failed" || ack.Kind == "trip" {
		t.Fatalf("expected truthful error ack, got %+v", ack)
	}
}

func TestSelectTripStore(t *testing.T) {
	// Refuses nil pool when DATABASE_URL is set.
	if store, err := selectTripStore("postgres://geo_app:pw@localhost:5432/geo", nil); err == nil || store != nil {
		t.Fatalf("expected error when DATABASE_URL is set with nil pool, got store=%T err=%v", store, err)
	}
	// Returns PostgresTripStore (never MemoryTripStore) when pool is non-nil.
	nonNilPool := &pgxpool.Pool{}
	store, err := selectTripStore("postgres://geo_app:pw@localhost:5432/geo", nonNilPool)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := store.(*PostgresTripStore); !ok {
		t.Fatalf("expected *PostgresTripStore, got %T", store)
	}
	// Empty DATABASE_URL and nil pool returns MemoryTripStore for local/unit tests.
	memStore, err := selectTripStore("", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := memStore.(*MemoryTripStore); !ok {
		t.Fatalf("expected *MemoryTripStore, got %T", memStore)
	}
}

func TestPerFrameHMACAndRevokedDevice(t *testing.T) {
	store := auth.NewMemoryStore()
	secret := []byte("0123456789abcdef0123456789abcdef")
	ownerID := "11111111-1111-1111-1111-111111111111"
	devID := "22222222-2222-2222-2222-222222222222"
	revokedDevID := "33333333-3333-3333-3333-333333333333"

	seedOwnerDeviceSession(t, store, ownerID, devID, secret, auth.DeviceActive)
	if err := store.CreateDevice(context.Background(), auth.Device{
		ID:           revokedDevID,
		OwnerID:      ownerID,
		Label:        "Stolen Phone",
		Platform:     "ios",
		Status:       auth.DeviceRevoked,
		IngestSecret: secret,
		CreatedAt:    time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	devAuth := NewDeviceAuth(nil)
	devAuth.Lookup = &AuthStoreDeviceLookup{Store: store}
	devAuth.RequireFrameSignature = true
	fixedNow := time.Unix(1_700_000_000, 0).UTC()
	devAuth.now = func() time.Time { return fixedNow }

	g := testGateway(t)
	g.AuthStore = store
	g.DeviceAuth = devAuth

	ctx := context.Background()
	ts := strconv.FormatInt(fixedNow.Unix(), 10)
	validSig := SignTelemetryFrame(secret, devID, 10, 23.8103, 90.4125, ts)

	// 1. Valid per-frame HMAC accepted.
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(10),
		Latitude:  f64(23.8103),
		Longitude: f64(90.4125),
		Timestamp: FlexTimestamp(ts),
		Signature: validSig,
	})
	if !ack.OK || ack.Mode != "volatile" {
		t.Fatalf("expected valid signed frame accepted, got %+v", ack)
	}

	// 2. Valid per-frame HMAC signed with EncodeB64(secret) (as returned by ConfirmEnrollment) also accepted.
	b64Sig := SignTelemetryFrame([]byte(auth.EncodeB64(secret)), devID, 11, 23.8104, 90.4126, ts)
	ackB64 := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(11),
		Latitude:  f64(23.8104),
		Longitude: f64(90.4126),
		Timestamp: FlexTimestamp(ts),
		Signature: b64Sig,
	})
	if !ackB64.OK {
		t.Fatalf("expected base64-secret signed frame accepted, got %+v", ackB64)
	}

	// 3. Tampered coordinate with original signature rejected.
	tampered := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(10),
		Latitude:  f64(23.9999), // tampered!
		Longitude: f64(90.4125),
		Timestamp: FlexTimestamp(ts),
		Signature: validSig,
	})
	if tampered.OK || tampered.Error != "invalid_signature" {
		t.Fatalf("expected tampered frame rejected, got %+v", tampered)
	}

	// 4. Unsigned frame rejected when enrolled device has IngestSecret.
	unsigned := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(12),
		Latitude:  f64(23.8103),
		Longitude: f64(90.4125),
	})
	if unsigned.OK || unsigned.Error != "invalid_signature" {
		t.Fatalf("expected unsigned frame rejected, got %+v", unsigned)
	}

	// 5. Revoked device rejected on frame AND on WS handshake.
	revokedSig := SignTelemetryFrame(secret, revokedDevID, 1, 23.81, 90.41, ts)
	revAck := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  revokedDevID,
		Seq:       i64(1),
		Latitude:  f64(23.81),
		Longitude: f64(90.41),
		Timestamp: FlexTimestamp(ts),
		Signature: revokedSig,
	})
	if revAck.OK || revAck.Error != "device_revoked" {
		t.Fatalf("expected revoked device rejected, got %+v", revAck)
	}
	hsSig := SignDevicePayload(string(secret), revokedDevID, "sess-1", ts, "")
	if _, err := devAuth.ValidateTelemetryAuthContext(ctx, revokedDevID, "sess-1", ts, hsSig, ""); !errors.Is(err, errDeviceRevoked) {
		t.Fatalf("expected errDeviceRevoked on handshake, got %v", err)
	}
}

func TestRecordingControlAuth(t *testing.T) {
	store := auth.NewMemoryStore()
	ownerA := "aaaa1111-1111-1111-1111-111111111111"
	ownerB := "bbbb2222-2222-2222-2222-222222222222"
	devA := "dddd1111-1111-1111-1111-111111111111"
	devB := "dddd2222-2222-2222-2222-222222222222"
	secret := []byte("0123456789abcdef0123456789abcdef")

	tokA := seedOwnerDeviceSession(t, store, ownerA, devA, secret, auth.DeviceActive)
	tokB := seedOwnerDeviceSession(t, store, ownerB, devB, secret, auth.DeviceActive)

	g := testGateway(t)
	g.AuthStore = store
	g.AdminToken = "super-secret-admin-token"
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	post := func(path, body string, cookies []*http.Cookie, bearer string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Unauthenticated start & stop MUST return 401.
	resp := post("/v1/devices/"+devA+"/recording/start", `{"trip_id":"t-1"}`, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth start, got %d", resp.StatusCode)
	}
	resp = post("/v1/devices/"+devA+"/recording/stop", ``, nil, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauth stop, got %d", resp.StatusCode)
	}

	// 2. Different owner session cookie MUST return 403.
	resp = post("/v1/devices/"+devA+"/recording/start", `{"trip_id":"t-1"}`, []*http.Cookie{{Name: "geo_session", Value: tokB}}, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-owner session, got %d", resp.StatusCode)
	}

	// 3. Valid owner session cookie succeeds.
	resp = post("/v1/devices/"+devA+"/recording/start", `{"trip_id":"t-1"}`, []*http.Cookie{{Name: "__Host-geo_session", Value: tokA}}, "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for owner session, got %d", resp.StatusCode)
	}
	if id, ok := g.Recording.ActiveTrip(devA); !ok || id != "t-1" {
		t.Fatalf("expected recording active for t-1, got %q %v", id, ok)
	}

	// 4. Valid admin bearer token succeeds for stop.
	resp = post("/v1/devices/"+devA+"/recording/stop", ``, nil, "super-secret-admin-token")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for admin token, got %d", resp.StatusCode)
	}
	if _, ok := g.Recording.ActiveTrip(devA); ok {
		t.Fatal("expected recording stopped")
	}
}

func TestConsentEnforcement(t *testing.T) {
	store := auth.NewMemoryStore()
	ownerID := "11111111-aaaa-1111-1111-111111111111"
	devID := "22222222-aaaa-2222-2222-222222222222"
	secret := []byte("0123456789abcdef0123456789abcdef")
	seedOwnerDeviceSession(t, store, ownerID, devID, secret, auth.DeviceActive)

	devAuth := NewDeviceAuth(nil)
	devAuth.Lookup = &AuthStoreDeviceLookup{Store: store}
	devAuth.RequireFrameSignature = false

	g := testGateway(t)
	g.AuthStore = store
	g.Consent = store
	g.DeviceAuth = devAuth

	ctx := context.Background()
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sig := SignTelemetryFrame(secret, devID, 1, 51.5, -0.12, ts)

	// 1. live_tracking not granted (revoked) -> NO Redis write + consent_denied ack.
	ack := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(1),
		Latitude:  f64(51.5),
		Longitude: f64(-0.12),
		Timestamp: FlexTimestamp(ts),
		Signature: sig,
	})
	if ack.OK || ack.Error != "consent_denied" || ack.Type != "telemetry.ack" {
		t.Fatalf("expected consent_denied when live_tracking missing, got %+v", ack)
	}
	if _, ok, _ := g.Live.Get(ctx, devID); ok {
		t.Fatal("must NOT write to Redis when live_tracking consent is denied")
	}

	// 2. Grant live_tracking, leave trip_recording revoked while recording active -> NO trip point + consent_denied.
	if err := store.UpsertConsent(ctx, auth.Consent{
		OwnerID: ownerID,
		Purpose: "live_tracking",
		Granted: true,
		Version: "1",
	}); err != nil {
		t.Fatal(err)
	}
	g.Recording.Start(devID, "trip-consent-1")
	ack2 := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(1),
		Latitude:  f64(51.5),
		Longitude: f64(-0.12),
		Timestamp: FlexTimestamp(ts),
		Signature: sig,
	})
	if ack2.OK || ack2.Error != "consent_denied" || ack2.Type != "telemetry.ack" {
		t.Fatalf("expected consent_denied when trip_recording missing, got %+v", ack2)
	}
	if pts := g.Trips.Points("trip-consent-1"); len(pts) != 0 {
		t.Fatalf("must NOT write trip points when trip_recording consent is denied: %d", len(pts))
	}

	// 3. Grant trip_recording -> succeeds and writes durable point.
	if err := store.UpsertConsent(ctx, auth.Consent{
		OwnerID: ownerID,
		Purpose: "trip_recording",
		Granted: true,
		Version: "1",
	}); err != nil {
		t.Fatal(err)
	}
	ack3 := g.HandleTelemetry(ctx, TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devID,
		Seq:       i64(1),
		Latitude:  f64(51.5),
		Longitude: f64(-0.12),
		Timestamp: FlexTimestamp(ts),
		Signature: sig,
	})
	if !ack3.OK || ack3.Kind != "trip" || ack3.Mode != "durable" {
		t.Fatalf("expected durable ack once both consents granted, got %+v", ack3)
	}
	if pts := g.Trips.Points("trip-consent-1"); len(pts) != 1 {
		t.Fatalf("expected 1 durable trip point, got %d", len(pts))
	}
}

func TestGeofenceCircleAndPolygonTransitions(t *testing.T) {
	store := auth.NewMemoryStore()
	ownerID := "11111111-beef-1111-1111-111111111111"
	devID := "22222222-beef-2222-2222-222222222222"
	secret := []byte("0123456789abcdef0123456789abcdef")
	tok := seedOwnerDeviceSession(t, store, ownerID, devID, secret, auth.DeviceActive)

	ctx := context.Background()
	_ = store.UpsertConsent(ctx, auth.Consent{OwnerID: ownerID, Purpose: "live_tracking", Granted: true, Version: "1"})

	// Verify GeoJSON polygon parsing as well.
	poly, err := parseGeoJSONPolygon(`{"type":"Polygon","coordinates":[[[10.0,10.0],[10.0,11.0],[11.0,11.0],[11.0,10.0],[10.0,10.0]]]}`)
	if err != nil {
		t.Fatalf("parseGeoJSONPolygon: %v", err)
	}

	provider := &stubGeofenceProvider{
		fences: []NamedGeofence{
			{
				Name: "Home Circle",
				Fence: geospatial.Geofence{
					ID:   "fence-circle-1",
					Kind: geospatial.FenceCircle,
					Circle: &geospatial.Circle{
						Center: geospatial.Point{Lat: 51.5000, Lon: -0.1000},
						Radius: 500, // 500m
					},
				},
			},
			{
				Name: "Office Box",
				Fence: geospatial.Geofence{
					ID:      "fence-poly-1",
					Kind:    geospatial.FencePolygon,
					Polygon: poly,
				},
			},
		},
	}
	recorder := &stubAlertRecorder{}
	hub := NewLiveHub()
	metrics := observability.NewMetrics("ingest-gateway")

	devAuth := NewDeviceAuth(nil)
	devAuth.Lookup = &AuthStoreDeviceLookup{Store: store}

	g := testGateway(t)
	g.AuthStore = store
	g.Consent = store
	g.DeviceAuth = devAuth
	g.Hub = hub
	g.Metrics = metrics
	g.Geofences = NewGeofenceEvaluator(provider, recorder, hub, metrics, nil)

	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	// Connect an authenticated owner WS client to observe alert.event frames.
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/v1/live"
	hdr := http.Header{"Cookie": []string{"geo_session=" + tok}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		t.Fatalf("dial live ws: %v", err)
	}
	defer conn.Close()

	// Consume initial live.hello.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var hello LiveHello
	if err := conn.ReadJSON(&hello); err != nil || hello.Type != "live.hello" {
		t.Fatalf("expected live.hello, got %+v err=%v", hello, err)
	}

	sendPoint := func(seq int64, lat, lon float64) TelemetryAck {
		ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		sig := SignTelemetryFrame(secret, devID, seq, lat, lon, ts)
		return g.HandleTelemetry(ctx, TelemetryMessage{
			Type:      "telemetry.point",
			DeviceID:  devID,
			Seq:       i64(seq),
			Latitude:  f64(lat),
			Longitude: f64(lon),
			Timestamp: FlexTimestamp(ts),
			Signature: sig,
		})
	}

	// 1. Outside both fences -> 0 alerts.
	if ack := sendPoint(1, 51.6000, -0.1000); !ack.OK {
		t.Fatalf("point 1 failed: %+v", ack)
	}
	if len(recorder.list()) != 0 {
		t.Fatalf("expected 0 alerts outside, got %d", len(recorder.list()))
	}

	// 2. Enter circle -> 1 geofence_enter alert + alert.event on hub.
	if ack := sendPoint(2, 51.5005, -0.1000); !ack.OK {
		t.Fatalf("point 2 failed: %+v", ack)
	}
	recs := recorder.list()
	if len(recs) != 1 || recs[0].Kind != "geofence_enter" || recs[0].GeofenceID != "fence-circle-1" {
		t.Fatalf("expected 1 circle enter alert, got %+v", recs)
	}

	// 3. Second point still inside circle -> 0 additional alerts.
	if ack := sendPoint(3, 51.5002, -0.1001); !ack.OK {
		t.Fatalf("point 3 failed: %+v", ack)
	}
	if len(recorder.list()) != 1 {
		t.Fatalf("expected still 1 alert when remaining inside, got %d", len(recorder.list()))
	}

	// 4. Exit circle -> 1 geofence_exit alert (total 2).
	if ack := sendPoint(4, 51.6000, -0.1000); !ack.OK {
		t.Fatalf("point 4 failed: %+v", ack)
	}
	recs = recorder.list()
	if len(recs) != 2 || recs[1].Kind != "geofence_exit" || recs[1].GeofenceID != "fence-circle-1" {
		t.Fatalf("expected circle exit alert, got %+v", recs)
	}

	// 5. Enter polygon -> 1 geofence_enter alert (total 3), stay inside -> 0, exit polygon -> 1 geofence_exit (total 4).
	if ack := sendPoint(5, 10.5, 10.5); !ack.OK {
		t.Fatalf("point 5 failed: %+v", ack)
	}
	if ack := sendPoint(6, 10.6, 10.6); !ack.OK {
		t.Fatalf("point 6 failed: %+v", ack)
	}
	if ack := sendPoint(7, 12.0, 12.0); !ack.OK {
		t.Fatalf("point 7 failed: %+v", ack)
	}
	recs = recorder.list()
	if len(recs) != 4 || recs[2].Kind != "geofence_enter" || recs[2].GeofenceID != "fence-poly-1" ||
		recs[3].Kind != "geofence_exit" || recs[3].GeofenceID != "fence-poly-1" {
		t.Fatalf("expected polygon enter+exit alerts, got %+v", recs)
	}

	// 6. Revoke live_tracking consent -> point inside circle emits 0 alerts!
	if err := store.RevokeConsent(ctx, ownerID, "live_tracking"); err != nil {
		t.Fatal(err)
	}
	revAck := sendPoint(8, 51.5000, -0.1000)
	if revAck.OK || revAck.Error != "consent_denied" {
		t.Fatalf("expected consent_denied after revoke, got %+v", revAck)
	}
	if len(recorder.list()) != 4 {
		t.Fatalf("revoked live_tracking must emit 0 alerts, got %d", len(recorder.list()))
	}

	// Verify alert.event frames were delivered on the live WS hub.
	alertEvents := 0
	for i := 0; i < 15; i++ {
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		_, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var env struct {
			Type string `json:"type"`
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(payload, &env); err == nil && env.Type == "alert.event" {
			alertEvents++
		}
	}
	if alertEvents != 4 {
		t.Fatalf("expected 4 alert.event WS messages on hub, got %d", alertEvents)
	}

	// Verify geo_alerts_emitted_total Prometheus counter incremented for both enter and exit.
	mResp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	mBody, _ := io.ReadAll(mResp.Body)
	mResp.Body.Close()
	if !strings.Contains(string(mBody), `geo_alerts_emitted_total{kind="geofence_enter",service="ingest-gateway"} 2`) ||
		!strings.Contains(string(mBody), `geo_alerts_emitted_total{kind="geofence_exit",service="ingest-gateway"} 2`) {
		t.Fatalf("expected geo_alerts_emitted_total enter=2 & exit=2, got metrics:\n%s", string(mBody))
	}
}

func TestTelemetryWSHandshakeHMACAndMidSessionRevoke(t *testing.T) {
	store := auth.NewMemoryStore()
	ownerID := "11111111-cafe-1111-1111-111111111111"
	devID := "22222222-cafe-2222-2222-222222222222"
	secret := []byte("0123456789abcdef0123456789abcdef")
	seedOwnerDeviceSession(t, store, ownerID, devID, secret, auth.DeviceActive)
	ctx := context.Background()
	_ = store.UpsertConsent(ctx, auth.Consent{OwnerID: ownerID, Purpose: "live_tracking", Granted: true, Version: "1"})

	devAuth := NewDeviceAuth(nil)
	devAuth.Lookup = &AuthStoreDeviceLookup{Store: store}
	devAuth.RequireFrameSignature = true

	g := testGateway(t)
	g.AuthStore = store
	g.Consent = store
	g.DeviceAuth = devAuth

	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/v1/telemetry"
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	hsSig := SignDevicePayload(auth.EncodeB64(secret), devID, "sess-ws", ts, "")

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"X-Device-Id":        []string{devID},
		"X-Device-Session":   []string{"sess-ws"},
		"X-Device-Timestamp": []string{ts},
		"X-Device-Signature": []string{hsSig},
	})
	if err != nil {
		t.Fatalf("dial telemetry ws: %v", err)
	}
	defer conn.Close()

	// 1. Signed frame accepted with canonical + legacy fields.
	frameSig := SignTelemetryFrame(secret, devID, 1, 23.8103, 90.4125, ts)
	if err := conn.WriteJSON(map[string]any{
		"type":      "telemetry.point",
		"device_id": devID,
		"seq":       1,
		"latitude":  23.8103,
		"longitude": 90.4125,
		"timestamp": ts,
		"signature": frameSig,
	}); err != nil {
		t.Fatal(err)
	}
	var ack TelemetryAck
	if err := conn.ReadJSON(&ack); err != nil {
		t.Fatal(err)
	}
	if !ack.OK || ack.Type != "telemetry.ack" || ack.Kind != "live" || ack.Mode != "volatile" || ack.Seq != 1 {
		t.Fatalf("unexpected ack: %+v", ack)
	}

	// 2. Tampered frame rejected over WS.
	if err := conn.WriteJSON(map[string]any{
		"type":      "telemetry.point",
		"device_id": devID,
		"seq":       2,
		"latitude":  99.0,
		"longitude": 90.4125,
		"timestamp": ts,
		"signature": frameSig,
	}); err != nil {
		t.Fatal(err)
	}
	var badAck TelemetryAck
	if err := conn.ReadJSON(&badAck); err != nil {
		t.Fatal(err)
	}
	if badAck.OK || badAck.Mode != "error" {
		t.Fatalf("expected error ack for invalid frame, got %+v", badAck)
	}

	// 3. Revoke device mid-session -> next frame rejected with device_revoked and socket closed.
	dev, err := store.GetDevice(ctx, devID)
	if err != nil {
		t.Fatal(err)
	}
	dev.Status = auth.DeviceRevoked
	if err := store.UpdateDevice(ctx, *dev); err != nil {
		t.Fatal(err)
	}
	frameSig3 := SignTelemetryFrame(secret, devID, 3, 23.8103, 90.4125, ts)
	if err := conn.WriteJSON(map[string]any{
		"type":      "telemetry.point",
		"device_id": devID,
		"seq":       3,
		"latitude":  23.8103,
		"longitude": 90.4125,
		"timestamp": ts,
		"signature": frameSig3,
	}); err != nil {
		t.Fatal(err)
	}
	var revAck TelemetryAck
	if err := conn.ReadJSON(&revAck); err != nil {
		t.Fatal(err)
	}
	if revAck.OK || revAck.Error != "device_revoked" {
		t.Fatalf("expected device_revoked ack, got %+v", revAck)
	}
}

func TestLiveWSSessionCookieHelloUpdateAndIdleTimeout(t *testing.T) {
	store := auth.NewMemoryStore()
	ownerA := "aaaa3333-3333-3333-3333-333333333333"
	ownerB := "bbbb4444-4444-4444-4444-444444444444"
	devA := "dddd3333-3333-3333-3333-333333333333"
	devB := "dddd4444-4444-4444-4444-444444444444"
	secret := []byte("0123456789abcdef0123456789abcdef")

	tokA := seedOwnerDeviceSession(t, store, ownerA, devA, secret, auth.DeviceActive)
	_ = seedOwnerDeviceSession(t, store, ownerB, devB, secret, auth.DeviceActive)

	devAuth := NewDeviceAuth(nil)
	devAuth.Lookup = &AuthStoreDeviceLookup{Store: store}

	g := testGateway(t)
	g.AuthStore = store
	g.DeviceAuth = devAuth
	g.LiveReadTimeout = 200 * time.Millisecond
	g.LivePingInterval = 60 * time.Millisecond

	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	// Wildcard token must be rejected.
	if _, err := NewLiveClientAuth(map[string]string{"bad-wildcard": "*"}).Authorize("Bearer bad-wildcard"); err == nil {
		t.Fatal("expected wildcard live token rejected")
	}

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/v1/live"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Cookie": []string{"geo_session=" + tokA},
	})
	if err != nil {
		t.Fatalf("dial live ws with session cookie: %v", err)
	}
	defer conn.Close()

	// Disable pong responses so we can verify idle/zombie read-timeout closure later,
	// after first checking live.hello and live.update.
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var hello LiveHello
	if err := conn.ReadJSON(&hello); err != nil {
		t.Fatalf("read live.hello: %v", err)
	}
	if hello.Type != "live.hello" || hello.ServerTime == "" || hello.OwnerID != ownerA {
		t.Fatalf("unexpected live.hello: %+v", hello)
	}

	// Owner B device update must NOT leak to Owner A's socket.
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sigB := SignTelemetryFrame(secret, devB, 1, 12.34, 56.78, ts)
	if ack := g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devB,
		Seq:       i64(1),
		Latitude:  f64(12.34),
		Longitude: f64(56.78),
		Timestamp: FlexTimestamp(ts),
		Signature: sigB,
	}); !ack.OK {
		t.Fatalf("devB telemetry failed: %+v", ack)
	}

	// Owner A device update MUST be delivered as live.update with both canonical & legacy lat/lon fields.
	sigA := SignTelemetryFrame(secret, devA, 1, 51.5074, -0.1278, ts)
	if ack := g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:      "telemetry.point",
		DeviceID:  devA,
		Seq:       i64(1),
		Latitude:  f64(51.5074),
		Longitude: f64(-0.1278),
		Timestamp: FlexTimestamp(ts),
		Signature: sigA,
	}); !ack.OK {
		t.Fatalf("devA telemetry failed: %+v", ack)
	}

	var upd LiveUpdate
	if err := conn.ReadJSON(&upd); err != nil {
		t.Fatalf("read live.update: %v", err)
	}
	if upd.Type != "live.update" || upd.Event != "upsert" || upd.DeviceID != devA ||
		upd.Latitude == nil || *upd.Latitude != 51.5074 || upd.Lat == nil || *upd.Lat != 51.5074 ||
		upd.Longitude == nil || *upd.Longitude != -0.1278 || upd.Lon == nil || *upd.Lon != -0.1278 ||
		upd.ServerTime == "" || upd.ExpiresAt == "" {
		t.Fatalf("unexpected live.update: %+v", upd)
	}

	// Verify idle/zombie socket is closed by server within LiveReadTimeout when client stops sending Pongs.
	conn.SetPingHandler(func(string) error { return nil }) // ignore server Pings (simulate zombie client)
	deadline := time.Now().Add(1500 * time.Millisecond)
	_ = conn.SetReadDeadline(deadline)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expected idle live WS socket to be closed by server within LiveReadTimeout")
		}
	}
	// Ensure hub unregisters the closed client.
	waitUntil := time.Now().Add(500 * time.Millisecond)
	for g.Hub.ClientCount() > 0 && time.Now().Before(waitUntil) {
		time.Sleep(10 * time.Millisecond)
	}
	if c := g.Hub.ClientCount(); c != 0 {
		t.Fatalf("expected 0 active hub clients after timeout, got %d", c)
	}
}

func TestStopClearsRedisImmediately(t *testing.T) {
	g := testGateway(t)
	ctx := context.Background()
	_ = g.HandleTelemetry(ctx, TelemetryMessage{Type: "location", DeviceID: "dev-1", Lat: f64(1), Lon: f64(1)})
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
	_ = g.HandleTelemetry(ctx, TelemetryMessage{Type: "location", DeviceID: "dev-1", Lat: f64(1), Lon: f64(1)})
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
	a := NewDeviceAuth(map[string]string{"dev-1": "secret-1"})
	a.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	ts := strconv.FormatInt(1_700_000_000, 10)
	sig := SignDevicePayload("secret-1", "dev-1", "sess", ts, "")
	if _, err := a.ValidateTelemetryAuth("dev-1", "sess", ts, sig, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ValidateTelemetryAuth("dev-1", "sess", ts, "deadbeef", ""); err == nil {
		t.Fatal("expected bad sig")
	}
}

func TestHealthzReadyzAndMetrics(t *testing.T) {
	g := testGateway(t)
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", path, resp.StatusCode, string(body))
		}
		if cc := resp.Header.Get("Cache-Control"); cc == "" {
			t.Fatalf("GET %s expected cache-control", path)
		}
		if path == "/metrics" && !strings.Contains(string(body), "geo_http_requests_total") {
			t.Fatalf("expected Prometheus metrics output, got: %s", string(body))
		}
	}
}

type dbOutageStore struct {
	*auth.MemoryStore
	sessionErr error
	deviceErr  error
}

func (s dbOutageStore) GetSessionByTokenHash(ctx context.Context, hash []byte) (*auth.Session, error) {
	if s.sessionErr != nil {
		return nil, s.sessionErr
	}
	return s.MemoryStore.GetSessionByTokenHash(ctx, hash)
}

func (s dbOutageStore) GetDevice(ctx context.Context, id string) (*auth.Device, error) {
	if s.deviceErr != nil {
		return nil, s.deviceErr
	}
	return s.MemoryStore.GetDevice(ctx, id)
}

type lookupErr struct{ err error }

func (l lookupErr) GetDeviceRecord(context.Context, string) (*DeviceRecord, error) {
	return nil, l.err
}

func TestTelemetryHandshakeDatabaseOutageIs503(t *testing.T) {
	g := testGateway(t)
	g.DeviceAuth = NewDeviceAuth(nil)
	g.DeviceAuth.Lookup = lookupErr{err: errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")}
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/ws/v1/telemetry", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Device-Id", "dev-down")
	req.Header.Set("X-Device-Session", "sess")
	req.Header.Set("X-Device-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Device-Signature", "abcd")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "database_unavailable") {
		t.Fatalf("body %s", body)
	}
}

func TestTelemetryHandshakeUnknownDeviceStays401(t *testing.T) {
	g := testGateway(t)
	g.DeviceAuth = NewDeviceAuth(nil)
	g.DeviceAuth.Lookup = lookupErr{err: auth.ErrNotFound}
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/ws/v1/telemetry", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Device-Id", "missing")
	req.Header.Set("X-Device-Session", "sess")
	req.Header.Set("X-Device-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	req.Header.Set("X-Device-Signature", "abcd")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestRecordingControlDatabaseOutageIs503AndMissingSessionStays401(t *testing.T) {
	base := auth.NewMemoryStore()
	ownerID := "11111111-cafe-1111-1111-111111111111"
	devID := "22222222-cafe-2222-2222-222222222222"
	token := seedOwnerDeviceSession(t, base, ownerID, devID, []byte("secret"), auth.DeviceActive)

	down := dbOutageStore{
		MemoryStore: base,
		sessionErr:  errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"),
	}
	g := testGateway(t)
	g.AuthStore = down
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	post := func(cookie string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/devices/"+devID+"/recording/start", strings.NewReader(`{"trip_id":"trip-1"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "geo_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	outage := post(token)
	body, _ := io.ReadAll(outage.Body)
	outage.Body.Close()
	if outage.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("outage status %d body %s", outage.StatusCode, body)
	}

	g.AuthStore = base
	missing := post("not-a-session")
	missing.Body.Close()
	if missing.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing session status %d", missing.StatusCode)
	}

	anon := post("")
	anon.Body.Close()
	if anon.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous status %d", anon.StatusCode)
	}

	deviceDown := dbOutageStore{
		MemoryStore: base,
		deviceErr:   errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"),
	}
	g.AuthStore = deviceDown
	devResp := post(token)
	devBody, _ := io.ReadAll(devResp.Body)
	devResp.Body.Close()
	if devResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("device lookup status %d body %s", devResp.StatusCode, devBody)
	}

	// The same server accepts the call once the store answers again.
	g.AuthStore = base
	recovered := post(token)
	recBody, _ := io.ReadAll(recovered.Body)
	recovered.Body.Close()
	if recovered.StatusCode != http.StatusOK {
		t.Fatalf("recovered status %d body %s", recovered.StatusCode, recBody)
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

func TestLiveWSDatabaseOutageIs503AndMissingSessionStays401(t *testing.T) {
	base := auth.NewMemoryStore()
	ownerID := "11111111-cafe-1111-1111-111111111111"
	devID := "22222222-cafe-2222-2222-222222222222"
	token := seedOwnerDeviceSession(t, base, ownerID, devID, []byte("secret"), auth.DeviceActive)

	g := testGateway(t)
	g.AuthStore = dbOutageStore{
		MemoryStore: base,
		sessionErr:  fmt.Errorf("session store: %w", errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")),
	}
	srv := httptest.NewServer(NewRouter(g))
	t.Cleanup(srv.Close)

	get := func(cookie string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/ws/v1/live", nil)
		if err != nil {
			t.Fatal(err)
		}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "geo_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	outage := get(token)
	body, _ := io.ReadAll(outage.Body)
	outage.Body.Close()
	if outage.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("outage status %d body %s", outage.StatusCode, body)
	}
	if strings.Contains(string(body), "dial tcp") || strings.Contains(string(body), "connection refused") {
		t.Fatalf("503 leaked internal error: %s", body)
	}

	anon := get("")
	anon.Body.Close()
	if anon.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anonymous status %d", anon.StatusCode)
	}

	g.AuthStore = base
	recovered := get(token)
	recBody, _ := io.ReadAll(recovered.Body)
	recovered.Body.Close()
	if recovered.StatusCode == http.StatusServiceUnavailable || recovered.StatusCode == http.StatusUnauthorized {
		t.Fatalf("recovered status %d body %s", recovered.StatusCode, recBody)
	}
}

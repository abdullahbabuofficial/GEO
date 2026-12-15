package main

import (
	"bytes"
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
)

var (
	benchAckSink        TelemetryAck
	benchTransitionSink geospatial.Transition
	benchInsideSink     bool
)

type benchAllowConsent struct{}

func (benchAllowConsent) IsConsentGranted(_ context.Context, _, _ string) (bool, error) {
	return true, nil
}

func BenchmarkSignAndVerifyTelemetryFrame(b *testing.B) {
	fixedNow := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	ts := strconv.FormatInt(fixedNow.Unix(), 10)
	hmacKey := bytes.Repeat([]byte("bench-"), 6)[:32]
	deviceID := "dev-bench-1"
	lat, lon := 51.507412, -0.127834

	da := &DeviceAuth{
		RequireFrameSignature: true,
		MaxSkew:               5 * time.Minute,
		now:                   func() time.Time { return fixedNow },
	}
	rec := &DeviceRecord{
		ID:           deviceID,
		OwnerID:      "owner-bench",
		Status:       auth.DeviceActive,
		IngestSecret: hmacKey,
		FromStore:    true,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		seq := int64(i + 1)
		sig := SignTelemetryFrame(hmacKey, deviceID, seq, lat, lon, ts)
		if err := da.VerifyTelemetryFrame(rec, deviceID, seq, lat, lon, ts, sig); err != nil {
			b.Fatalf("VerifyTelemetryFrame failed: %v", err)
		}
	}
}

func BenchmarkHandleTelemetryLive(b *testing.B) {
	ctx := context.Background()
	hub := NewLiveHub()
	sub := &liveClient{
		ownerID: "owner-bench",
		send:    make(chan []byte, 4),
	}
	hub.register(sub)
	b.Cleanup(func() {
		hub.unregister(sub)
	})

	gw := &Gateway{
		Live:      NewLiveStore(nil),
		Trips:     NewMemoryTripStore(),
		Recording: NewRecordingRegistry(),
		Hub:       hub,
		Consent:   benchAllowConsent{},
		// Exceeds 90s cap to exercise privacy.ClampLiveTTL on every live frame.
		LiveTTL: 120 * time.Second,
		Metrics: observability.NewMetrics("ingest-gateway"),
	}

	claims := &DeviceClaims{
		DeviceID: "dev-bench-1",
		OwnerID:  "owner-bench",
	}
	lat := 51.507412
	lon := -0.127834
	acc := 6.5
	speed := 4.2
	heading := 92.5
	mocked := false
	seq := int64(0)
	msg := TelemetryMessage{
		Type:       "telemetry.point",
		DeviceID:   "dev-bench-1",
		Seq:        &seq,
		Latitude:   &lat,
		Longitude:  &lon,
		AccuracyM:  &acc,
		SpeedMPS:   &speed,
		HeadingDeg: &heading,
		RecordedAt: "2026-12-15T12:00:00Z",
		Mocked:     &mocked,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		seq = int64(i + 1)
		ack := gw.HandleTelemetryWithClaims(ctx, msg, claims)
		if !ack.OK || ack.Kind != "live" || ack.Mode != "volatile" {
			b.Fatalf("unexpected ack: %+v", ack)
		}
		select {
		case <-sub.send:
		default:
			b.Fatal("expected live broadcast frame on owner subscriber")
		}
		benchAckSink = ack
	}
}

func BenchmarkGeofenceEvalCircle(b *testing.B) {
	fence := geospatial.Geofence{
		ID:   "fence-circle-bench",
		Kind: geospatial.FenceCircle,
		Circle: &geospatial.Circle{
			Center: geospatial.Point{Lat: 51.5080, Lon: -0.1280},
			Radius: 500.0,
		},
	}
	pts := [2]geospatial.Point{
		{Lat: 51.5085, Lon: -0.1275}, // inside
		{Lat: 51.5200, Lon: -0.1000}, // outside
	}

	inside := false
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr, nextInside := geospatial.DetectTransitionFromState(&inside, fence, pts[i&1])
		inside = nextInside
		benchTransitionSink = tr
	}
	benchInsideSink = inside
}

func BenchmarkGeofenceEvalPolygon(b *testing.B) {
	ring := geospatial.CircleRingCoords(51.5080, -0.1280, 500.0, 16)[0]
	verts := make([]geospatial.Point, 0, len(ring)-1)
	for i := 0; i < len(ring)-1; i++ {
		verts = append(verts, geospatial.Point{Lat: ring[i][1], Lon: ring[i][0]})
	}
	fence := geospatial.Geofence{
		ID:      "fence-polygon-bench",
		Kind:    geospatial.FencePolygon,
		Polygon: &geospatial.Polygon{Vertices: verts},
	}
	pts := [2]geospatial.Point{
		{Lat: 51.5085, Lon: -0.1275}, // inside
		{Lat: 51.5200, Lon: -0.1000}, // outside
	}
	if !fence.Contains(pts[0]) || fence.Contains(pts[1]) {
		b.Fatal("polygon benchmark fixtures invalid")
	}

	inside := false
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tr, nextInside := geospatial.DetectTransitionFromState(&inside, fence, pts[i&1])
		inside = nextInside
		benchTransitionSink = tr
	}
	benchInsideSink = inside
}

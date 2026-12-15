package main

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/abdullahbabuofficial/GEO/internal/observability"
)

func FuzzParseTelemetry(f *testing.F) {
	f.Add([]byte(`{"type":"telemetry.point","device_id":"dev-1","lat":51.5,"lon":-0.12}`))
	f.Add([]byte(`{"type":"location","device_id":"d","latitude":0,"longitude":0}`))
	f.Add([]byte(`{"lat":1,"lon":2,"device_id":"dev-1"}`))
	f.Add([]byte(`{"device_id":"设备","lat":1,"lon":2,"observed_at":"nope"}`))
	f.Add([]byte(`not json`))
	f.Add([]byte{})
	g := &Gateway{
		Live:      NewLiveStore(nil),
		Trips:     NewMemoryTripStore(),
		Recording: NewRecordingRegistry(),
		Hub:       NewLiveHub(),
		LiveTTL:   90 * time.Second,
		Metrics:   observability.NewMetrics("ingest-fuzz"),
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var msg TelemetryMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			return
		}
		ack := g.HandleTelemetry(context.Background(), msg)
		lat, lon, present := extractCoordinates(msg)
		if ack.OK && present && (math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0)) {
			t.Fatalf("accepted non-finite coordinates")
		}
		if ack.OK && msg.DeviceID != "" && !utf8.ValidString(msg.DeviceID) {
			t.Fatalf("accepted invalid device id")
		}
	})
}

func FuzzParseGeoJSONPolygon(f *testing.F) {
	f.Add(`{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}`)
	f.Add(`{"type":"Point","coordinates":[0,0]}`)
	f.Add(`not json`)
	f.Add(``)
	f.Fuzz(func(t *testing.T, raw string) {
		poly, err := parseGeoJSONPolygon(raw)
		if err != nil {
			return
		}
		if poly == nil || len(poly.Vertices) < 3 {
			t.Fatalf("parser returned an unusable polygon")
		}
	})
}

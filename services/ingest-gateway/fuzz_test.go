package main

import (
	"context"
	"math"
	"testing"
	"time"
	"unicode/utf8"
)

func TestRejectsNonFiniteAndOutOfRangeCoordinates(t *testing.T) {
	g := testGateway(t)
	cases := []TelemetryMessage{
		{Type: "location", DeviceID: "dev-1", Lat: math.NaN(), Lon: 1},
		{Type: "location", DeviceID: "dev-1", Lat: 1, Lon: math.Inf(1)},
		{Type: "location", DeviceID: "dev-1", Lat: 91, Lon: 0},
		{Type: "location", DeviceID: "dev-1", Lat: 0, Lon: 181},
		{Type: "telemetry.point", DeviceID: "dev-1", Latitude: -91, Longitude: 10},
	}
	for _, msg := range cases {
		ack := g.HandleTelemetry(context.Background(), msg)
		if ack.OK || ack.Error != "invalid_coordinates" {
			t.Fatalf("msg=%+v ack=%+v", msg, ack)
		}
	}
}

func TestRejectsBadTimestamp(t *testing.T) {
	g := testGateway(t)
	ack := g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:       "location",
		DeviceID:   "dev-1",
		Lat:        1,
		Lon:        2,
		ObservedAt: "not-a-time",
	})
	if ack.OK || ack.Error != "bad_timestamp" {
		t.Fatalf("ack=%+v", ack)
	}
	ack = g.HandleTelemetry(context.Background(), TelemetryMessage{
		Type:       "location",
		DeviceID:   "设备-1",
		Lat:        1,
		Lon:        2,
		ObservedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if !ack.OK {
		t.Fatalf("unicode device id rejected: %+v", ack)
	}
}

func FuzzParseTelemetry(f *testing.F) {
	f.Add([]byte(`{"type":"telemetry.point","device_id":"dev-1","lat":51.5,"lon":-0.12}`))
	f.Add([]byte(`{"type":"location","device_id":"d","latitude":0,"longitude":0}`))
	f.Add([]byte(`{"lat":NaN,"lon":1}`))
	f.Add([]byte(`{"device_id":"设备","lat":1,"lon":2,"observed_at":"nope"}`))
	f.Add([]byte(`not json`))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		msg, err := parseTelemetry(data)
		if err != nil {
			return
		}
		g := &Gateway{
			Live:      NewLiveStore(nil),
			Trips:     NewMemoryTripStore(),
			Recording: NewRecordingRegistry(),
			Hub:       NewLiveHub(),
			LiveTTL:   90 * time.Second,
		}
		ack := g.HandleTelemetry(context.Background(), msg)
		if ack.OK && (math.IsNaN(msg.Lat) || math.IsInf(msg.Lat, 0) || math.IsNaN(msg.Lon) || math.IsInf(msg.Lon, 0)) {
			t.Fatalf("accepted non-finite coordinates: %+v", msg)
		}
		if !utf8.ValidString(msg.DeviceID) && ack.OK {
			t.Fatalf("accepted invalid device id")
		}
	})
}

func FuzzCoordinates(f *testing.F) {
	f.Add(51.5, -0.12)
	f.Add(math.NaN(), 0.0)
	f.Add(math.Inf(1), 1.0)
	f.Add(90.0, 180.0)
	f.Add(-90.0, -180.0)
	f.Add(90.1, 0.0)
	f.Fuzz(func(t *testing.T, lat, lon float64) {
		ok := coordinatesOK(lat, lon)
		bad := math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) ||
			lat < -90 || lat > 90 || lon < -180 || lon > 180
		if bad == ok {
			t.Fatalf("lat=%v lon=%v ok=%v", lat, lon, ok)
		}
	})
}

func FuzzTimestamps(f *testing.F) {
	f.Add("2026-12-15T00:00:00Z")
	f.Add("not-a-time")
	f.Add("")
	f.Add("2026-12-15T00:00:00.123456789Z")
	f.Fuzz(func(t *testing.T, raw string) {
		_ = validTimestamp(raw)
		if raw == "" {
			return
		}
		msg := TelemetryMessage{Type: "location", DeviceID: "dev-1", Lat: 1, Lon: 2, ObservedAt: raw}
		g := &Gateway{
			Live:      NewLiveStore(nil),
			Trips:     NewMemoryTripStore(),
			Recording: NewRecordingRegistry(),
			Hub:       NewLiveHub(),
			LiveTTL:   time.Second,
		}
		ack := g.HandleTelemetry(context.Background(), msg)
		if validTimestamp(raw) {
			if !ack.OK {
				t.Fatalf("valid timestamp rejected: %q ack=%+v", raw, ack)
			}
			return
		}
		if ack.OK || ack.Error != "bad_timestamp" {
			t.Fatalf("bad timestamp accepted: %q ack=%+v", raw, ack)
		}
	})
}

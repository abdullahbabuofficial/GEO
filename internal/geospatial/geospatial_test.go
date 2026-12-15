package geospatial

import (
	"testing"
	"time"
)

func TestPointInCircle_KnownFixture(t *testing.T) {
	// Trafalgar Square-ish center
	c := Circle{Center: Point{Lat: 51.508, Lon: -0.128}, Radius: 500}
	inside := Point{Lat: 51.5085, Lon: -0.1275}
	outside := Point{Lat: 51.52, Lon: -0.10}

	if !PointInCircle(inside, c) {
		t.Fatal("expected inside")
	}
	if PointInCircle(outside, c) {
		t.Fatal("expected outside")
	}
	if !PointInCircle(c.Center, c) {
		t.Fatal("center must be inside")
	}
}

func TestPointInPolygon_Square(t *testing.T) {
	// Unit square in lon/lat space around (0,0)
	poly := Polygon{Vertices: []Point{
		{Lat: 0, Lon: 0},
		{Lat: 0, Lon: 1},
		{Lat: 1, Lon: 1},
		{Lat: 1, Lon: 0},
	}}
	if !PointInPolygon(Point{Lat: 0.5, Lon: 0.5}, poly) {
		t.Fatal("center of square should be inside")
	}
	if PointInPolygon(Point{Lat: 1.5, Lon: 0.5}, poly) {
		t.Fatal("outside point flagged inside")
	}
	// Vertex / edge
	if !PointInPolygon(Point{Lat: 0, Lon: 0}, poly) {
		t.Fatal("vertex should count as inside")
	}
}

func TestHaversine_LondonParisApprox(t *testing.T) {
	london := Point{Lat: 51.5074, Lon: -0.1278}
	paris := Point{Lat: 48.8566, Lon: 2.3522}
	d := HaversineMeters(london, paris)
	// ~343 km
	if d < 330_000 || d > 360_000 {
		t.Fatalf("unexpected distance %.0f m", d)
	}
}

func TestGeofenceEnterExit(t *testing.T) {
	fence := Geofence{
		ID:   "hq",
		Kind: FenceCircle,
		Circle: &Circle{
			Center: Point{Lat: 51.508, Lon: -0.128},
			Radius: 200,
		},
	}
	outside := Point{Lat: 51.52, Lon: -0.10}
	inside := Point{Lat: 51.5081, Lon: -0.1281}

	if got := DetectTransition(fence, &outside, inside); got != TransitionEnter {
		t.Fatalf("enter: got %s", got)
	}
	if got := DetectTransition(fence, &inside, outside); got != TransitionExit {
		t.Fatalf("exit: got %s", got)
	}
	if got := DetectTransition(fence, &inside, inside); got != TransitionNone {
		t.Fatalf("stay: got %s", got)
	}
	if got := DetectTransition(fence, nil, inside); got != TransitionEnter {
		t.Fatalf("first inside: got %s", got)
	}
}

func TestImpossibleMovement(t *testing.T) {
	a := Point{Lat: 51.5074, Lon: -0.1278}
	b := Point{Lat: 48.8566, Lon: 2.3522} // Paris
	t0 := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(10 * time.Second)

	res := ImpossibleMovement(a, b, t0, t1, DefaultMaxSpeedMPS)
	if !res.Impossible || res.Reason != "speed_exceeds_ceiling" {
		t.Fatalf("expected impossible teleport: %+v", res)
	}

	slow := ImpossibleMovement(a, Point{Lat: 51.5075, Lon: -0.1279}, t0, t0.Add(time.Minute), DefaultMaxSpeedMPS)
	if slow.Impossible {
		t.Fatalf("short walk should be possible: %+v", slow)
	}
}

func TestTeleportJump(t *testing.T) {
	a := Point{Lat: 0, Lon: 0}
	b := Point{Lat: 1, Lon: 1}
	t0 := time.Now()
	if !TeleportJump(a, b, t0, t0.Add(2*time.Second), 1000, 5*time.Second) {
		t.Fatal("expected teleport")
	}
	if TeleportJump(a, a, t0, t0.Add(time.Second), 1000, 5*time.Second) {
		t.Fatal("same point is not a teleport")
	}
}

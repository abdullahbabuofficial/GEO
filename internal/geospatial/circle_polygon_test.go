package geospatial

import "testing"

func TestCircleRingCoordsClosed(t *testing.T) {
	coords := CircleRingCoords(51.5, -0.12, 100, 16)
	if len(coords) != 1 {
		t.Fatalf("rings=%d", len(coords))
	}
	ring := coords[0]
	if len(ring) != 17 {
		t.Fatalf("len=%d want 17", len(ring))
	}
	first, last := ring[0], ring[len(ring)-1]
	if first[0] != last[0] || first[1] != last[1] {
		t.Fatalf("ring not closed: first=%v last=%v", first, last)
	}
}

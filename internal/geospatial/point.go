// Package geospatial provides geofence geometry and movement sanity helpers.
package geospatial

import "math"

const earthRadiusM = 6371000.0

// Point is a WGS84 coordinate in decimal degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// Circle is a circular geofence defined by center and radius in meters.
type Circle struct {
	Center Point   `json:"center"`
	Radius float64 `json:"radius_m"`
}

// Polygon is a closed ring of vertices (first vertex need not repeat last).
type Polygon struct {
	Vertices []Point `json:"vertices"`
}

// HaversineMeters returns the great-circle distance between a and b in meters.
func HaversineMeters(a, b Point) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLat := (b.Lat - a.Lat) * math.Pi / 180
	dLon := (b.Lon - a.Lon) * math.Pi / 180

	sinDLat := math.Sin(dLat / 2)
	sinDLon := math.Sin(dLon / 2)
	h := sinDLat*sinDLat + math.Cos(lat1)*math.Cos(lat2)*sinDLon*sinDLon
	return 2 * earthRadiusM * math.Asin(math.Min(1, math.Sqrt(h)))
}

// PointInCircle reports whether p is within circle radius (inclusive).
func PointInCircle(p Point, c Circle) bool {
	if c.Radius < 0 {
		return false
	}
	return HaversineMeters(p, c.Center) <= c.Radius
}

// PointInPolygon uses ray casting (even-odd rule). Boundary points count as inside.
func PointInPolygon(p Point, poly Polygon) bool {
	n := len(poly.Vertices)
	if n < 3 {
		return false
	}
	if onBoundary(p, poly) {
		return true
	}

	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		yi, xi := poly.Vertices[i].Lat, poly.Vertices[i].Lon
		yj, xj := poly.Vertices[j].Lat, poly.Vertices[j].Lon
		intersect := ((yi > p.Lat) != (yj > p.Lat)) &&
			(p.Lon < (xj-xi)*(p.Lat-yi)/(yj-yi+1e-15)+xi)
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}

func onBoundary(p Point, poly Polygon) bool {
	n := len(poly.Vertices)
	for i := 0; i < n; i++ {
		a := poly.Vertices[i]
		b := poly.Vertices[(i+1)%n]
		if pointOnSegment(p, a, b) {
			return true
		}
	}
	return false
}

func pointOnSegment(p, a, b Point) bool {
	const eps = 1e-9
	cross := (p.Lon-a.Lon)*(b.Lat-a.Lat) - (p.Lat-a.Lat)*(b.Lon-a.Lon)
	if math.Abs(cross) > eps {
		return false
	}
	dot := (p.Lon-a.Lon)*(b.Lon-a.Lon) + (p.Lat-a.Lat)*(b.Lat-a.Lat)
	if dot < 0 {
		return false
	}
	lenSq := (b.Lon-a.Lon)*(b.Lon-a.Lon) + (b.Lat-a.Lat)*(b.Lat-a.Lat)
	return dot <= lenSq+eps
}

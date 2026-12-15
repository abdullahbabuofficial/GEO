package geospatial

import "math"

// CircleRingCoords returns a GeoJSON Polygon coordinates ring approximating
// a circle centered at (lat, lon) with radiusM meters.
// Output shape: [ [ [lon, lat], ... ] ] (closed ring).
func CircleRingCoords(lat, lon, radiusM float64, sides int) [][][]float64 {
	if sides < 8 {
		sides = 32
	}
	if radiusM <= 0 {
		radiusM = 1
	}
	ring := make([][]float64, 0, sides+1)
	for i := 0; i < sides; i++ {
		bearing := float64(i) * 2 * math.Pi / float64(sides)
		p := DestinationPoint(Point{Lat: lat, Lon: lon}, radiusM, bearing)
		ring = append(ring, []float64{p.Lon, p.Lat})
	}
	// Close the ring.
	ring = append(ring, []float64{ring[0][0], ring[0][1]})
	return [][][]float64{ring}
}

// DestinationPoint moves from start by distanceM along bearingRad (0 = north, clockwise).
func DestinationPoint(start Point, distanceM, bearingRad float64) Point {
	δ := distanceM / earthRadiusM
	θ := bearingRad
	φ1 := start.Lat * math.Pi / 180
	λ1 := start.Lon * math.Pi / 180

	sinφ1 := math.Sin(φ1)
	cosφ1 := math.Cos(φ1)
	sinδ := math.Sin(δ)
	cosδ := math.Cos(δ)

	sinφ2 := sinφ1*cosδ + cosφ1*sinδ*math.Cos(θ)
	φ2 := math.Asin(sinφ2)
	y := math.Sin(θ) * sinδ * cosφ1
	x := cosδ - sinφ1*sinφ2
	λ2 := λ1 + math.Atan2(y, x)

	return Point{
		Lat: φ2 * 180 / math.Pi,
		Lon: math.Mod(λ2*180/math.Pi+540, 360) - 180,
	}
}

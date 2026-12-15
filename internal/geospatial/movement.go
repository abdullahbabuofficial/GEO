package geospatial

import "time"

// SpeedResult summarizes a pairwise speed check.
type SpeedResult struct {
	DistanceM   float64 `json:"distance_m"`
	DurationSec float64 `json:"duration_sec"`
	SpeedMPS    float64 `json:"speed_mps"`
	SpeedKPH    float64 `json:"speed_kph"`
	Impossible  bool    `json:"impossible"`
	Reason      string  `json:"reason,omitempty"`
}

// DefaultMaxSpeedMPS is ~360 km/h — above typical ground transport; air travel
// should be modeled with a higher ceiling by the caller.
const DefaultMaxSpeedMPS = 100.0

// SpeedBetween computes implied speed between two timestamped points.
// A non-positive duration yields Impossible=true.
func SpeedBetween(from, to Point, fromAt, toAt time.Time) SpeedResult {
	dist := HaversineMeters(from, to)
	dur := toAt.Sub(fromAt).Seconds()
	res := SpeedResult{DistanceM: dist, DurationSec: dur}
	if dur <= 0 {
		res.Impossible = true
		res.Reason = "non_positive_duration"
		return res
	}
	res.SpeedMPS = dist / dur
	res.SpeedKPH = res.SpeedMPS * 3.6
	return res
}

// ImpossibleMovement reports whether implied speed exceeds maxSpeedMPS.
// If maxSpeedMPS <= 0, DefaultMaxSpeedMPS is used.
func ImpossibleMovement(from, to Point, fromAt, toAt time.Time, maxSpeedMPS float64) SpeedResult {
	if maxSpeedMPS <= 0 {
		maxSpeedMPS = DefaultMaxSpeedMPS
	}
	res := SpeedBetween(from, to, fromAt, toAt)
	if res.Impossible {
		return res
	}
	if res.SpeedMPS > maxSpeedMPS {
		res.Impossible = true
		res.Reason = "speed_exceeds_ceiling"
	}
	return res
}

// TeleportJump is a convenience check for near-instant large displacement.
// maxGap is the maximum allowed duration for the jump threshold to apply.
func TeleportJump(from, to Point, fromAt, toAt time.Time, minDistanceM float64, maxGap time.Duration) bool {
	if maxGap <= 0 || minDistanceM <= 0 {
		return false
	}
	gap := toAt.Sub(fromAt)
	if gap < 0 || gap > maxGap {
		return false
	}
	return HaversineMeters(from, to) >= minDistanceM
}

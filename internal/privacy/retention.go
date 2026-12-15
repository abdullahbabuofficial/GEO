package privacy

import "time"

// Default retention windows for GEO Sentinel data classes.
const (
	// LiveLocationMaxTTL is the hard upper bound for volatile live coordinates.
	LiveLocationMaxTTL = 90 * time.Second

	// SessionDefaultTTL is the default owner session lifetime.
	SessionDefaultTTL = time.Hour

	// TripPointMinRetention is the default retention for explicitly recorded trip points (7 days).
	TripPointMinRetention = 7 * 24 * time.Hour

	// AuditLogMinRetention is the default retention for security audit events (90 days).
	AuditLogMinRetention = 90 * 24 * time.Hour

	// CarrierEvidenceMinRetention covers CAMARA verification evidence linked to trust scores.
	CarrierEvidenceMinRetention = 90 * 24 * time.Hour
)

// ClampLiveTTL returns ttl capped to LiveLocationMaxTTL and floored at 1 second.
// Zero or negative input yields LiveLocationMaxTTL.
func ClampLiveTTL(ttl time.Duration) time.Duration {
	if ttl <= 0 {
		return LiveLocationMaxTTL
	}
	if ttl > LiveLocationMaxTTL {
		return LiveLocationMaxTTL
	}
	if ttl < time.Second {
		return time.Second
	}
	return ttl
}

// Expired reports whether storedAt + retention is before now.
func Expired(storedAt time.Time, retention time.Duration, now time.Time) bool {
	if storedAt.IsZero() || retention <= 0 {
		return true
	}
	return !storedAt.Add(retention).After(now)
}

// RetainUntil returns the exclusive expiry instant for a retention window.
func RetainUntil(storedAt time.Time, retention time.Duration) time.Time {
	if storedAt.IsZero() || retention <= 0 {
		return time.Time{}
	}
	return storedAt.Add(retention)
}

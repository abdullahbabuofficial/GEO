package handlers

import "time"

// GeoPolygon is a GeoJSON Polygon (coordinates are [lon, lat]).
type GeoPolygon struct {
	Type        string        `json:"type"`
	Coordinates [][][]float64 `json:"coordinates"`
}

// LatLng is a WGS84 point with OpenAPI field names.
type LatLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Geofence matches contracts/schemas/Geofence.json / OpenAPI.
type Geofence struct {
	ID          string     `json:"id"`
	OwnerID     string     `json:"owner_id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Geometry    GeoPolygon `json:"geometry"`
	Center      *LatLng    `json:"center,omitempty"`
	RadiusM     *float64   `json:"radius_m,omitempty"`
	Triggers    []string   `json:"triggers"`
	Enabled     bool       `json:"enabled"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Trip matches OpenAPI Trip schema.
type Trip struct {
	ID             string     `json:"id"`
	OwnerID        string     `json:"owner_id"`
	DeviceID       string     `json:"device_id"`
	Status         string     `json:"status"` // recording | paused | stopped
	StartedAt      time.Time  `json:"started_at"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
	DistanceM      *float64   `json:"distance_m,omitempty"`
	PointCount     int        `json:"point_count"`
	RetentionUntil time.Time  `json:"retention_until"`
	CreatedAt      time.Time  `json:"created_at"`
}

// Alert matches OpenAPI Alert schema.
type Alert struct {
	ID          string         `json:"id"`
	OwnerID     string         `json:"owner_id"`
	DeviceID    string         `json:"device_id,omitempty"`
	GeofenceID  string         `json:"geofence_id,omitempty"`
	Kind        string         `json:"kind"`
	Severity    string         `json:"severity"`
	Title       string         `json:"title"`
	Body        string         `json:"body"`
	Payload     map[string]any `json:"payload,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	AckedAt     *time.Time     `json:"acked_at,omitempty"`
	DismissedAt *time.Time     `json:"dismissed_at,omitempty"`
}

// Consent matches OpenAPI Consent schema.
type Consent struct {
	ID        string     `json:"id,omitempty"`
	Purpose   string     `json:"purpose"`
	Granted   bool       `json:"granted"`
	Version   string     `json:"version"`
	GrantedAt *time.Time `json:"granted_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// LiveLocationPoint matches OpenAPI LiveLocationPoint.
type LiveLocationPoint struct {
	DeviceID   string    `json:"device_id"`
	RecordedAt time.Time `json:"recorded_at"`
	ReceivedAt time.Time `json:"received_at"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	AccuracyM  *float64  `json:"accuracy_m,omitempty"`
	SpeedMPS   *float64  `json:"speed_mps,omitempty"`
	HeadingDeg *float64  `json:"heading_deg,omitempty"`
	AltitudeM  *float64  `json:"altitude_m,omitempty"`
	Stale      bool      `json:"stale"`
	ExpiresAt  time.Time `json:"expires_at"`
	Mocked     *bool     `json:"mocked,omitempty"`
	// Simulated is true when the point is sample, mocked, or explicitly labeled simulated.
	Simulated bool `json:"simulated,omitempty"`
	// DataLabel is "simulated" for sample data so clients can render a badge.
	DataLabel string `json:"data_label,omitempty"`
}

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
	UpdatedAt time.Time  `json:"updated_at,omitempty"`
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
}

// TripPoint matches OpenAPI TripPoint schema with recorded telemetry metadata.
type TripPoint struct {
	Time       time.Time `json:"time"`
	TripID     string    `json:"trip_id"`
	DeviceID   string    `json:"device_id"`
	Latitude   float64   `json:"latitude"`
	Longitude  float64   `json:"longitude"`
	AccuracyM  *float64  `json:"accuracy_m,omitempty"`
	SpeedMPS   *float64  `json:"speed_mps,omitempty"`
	HeadingDeg *float64  `json:"heading_deg,omitempty"`
	AltitudeM  *float64  `json:"altitude_m,omitempty"`
	Confidence *float32  `json:"confidence,omitempty"`
	Source     string    `json:"source,omitempty"`
	Seq        *int64    `json:"seq,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
	ReceivedAt time.Time `json:"received_at"`
}

// CamaraSubscription represents an owner CAMARA carrier or simulator subscription.
type CamaraSubscription struct {
	ID          string    `json:"id"`
	OwnerID     string    `json:"owner_id"`
	DeviceID    string    `json:"device_id,omitempty"`
	Provider    string    `json:"provider"`
	ExternalID  string    `json:"external_id,omitempty"`
	EventType   string    `json:"event_type"`
	Status      string    `json:"status"`
	CallbackURL string    `json:"callback_url,omitempty"`
	Simulated   bool      `json:"simulated"`
	Mode        string    `json:"mode"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// AdminCamaraEvent is a strictly redacted view of a CAMARA evidence event (no MSISDN or coordinates).
type AdminCamaraEvent struct {
	ID         string    `json:"id"`
	EventID    string    `json:"event_id"`
	Provider   string    `json:"provider"`
	EventType  string    `json:"event_type"`
	DeviceID   string    `json:"device_id"`
	Simulated  bool      `json:"simulated"`
	Accepted   bool      `json:"accepted"`
	Reason     string    `json:"reason,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// BackupEntry describes a single backup artifact file discovered in GEO_BACKUP_DIR.
type BackupEntry struct {
	Name       string    `json:"name"`
	SizeBytes  int64     `json:"size_bytes"`
	ModifiedAt time.Time `json:"modified_at"`
}

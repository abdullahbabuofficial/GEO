package main

import "time"

// modeLabel is present on every simulator JSON response so callers can
// distinguish Simulated carrier evidence from a real Provider.
const modeLabel = "simulated"

// --- Location Verification 3.1.0 (CAMARA r4.3) ---

type deviceIdentifier struct {
	PhoneNumber             string `json:"phoneNumber,omitempty"`
	NetworkAccessIdentifier string `json:"networkAccessIdentifier,omitempty"`
	IPv4Addr                string `json:"ipv4Address,omitempty"`
	IPv6Addr                string `json:"ipv6Address,omitempty"`
}

type point struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type circleArea struct {
	AreaType string  `json:"areaType"` // "CIRCLE"
	Center   point   `json:"center"`
	Radius   float64 `json:"radius"` // meters
}

type verifyRequest struct {
	Device deviceIdentifier `json:"device"`
	Area   circleArea       `json:"area"`
	MaxAge *int             `json:"maxAge,omitempty"`
}

type verifyResponse struct {
	VerificationResult string `json:"verificationResult"` // TRUE | FALSE | PARTIAL | UNKNOWN
	MatchRate          *int   `json:"matchRate,omitempty"`
	LastLocationTime   string `json:"lastLocationTime,omitempty"`
	Mode               string `json:"mode"`
}

// --- Geofencing Subscriptions 0.6.0 (CAMARA r4.3) ---

type subscriptionDetail struct {
	Device deviceIdentifier `json:"device"`
	Area   circleArea       `json:"area"`
}

type subscriptionConfig struct {
	SubscriptionDetail     subscriptionDetail `json:"subscriptionDetail"`
	InitialEvent           bool               `json:"initialEvent,omitempty"`
	SubscriptionMaxEvents  *int               `json:"subscriptionMaxEvents,omitempty"`
	SubscriptionExpireTime *time.Time         `json:"subscriptionExpireTime,omitempty"`
}

type createSubscriptionRequest struct {
	Protocol string             `json:"protocol"` // HTTP
	Sink     string             `json:"sink"`
	Types    []string           `json:"types"`
	Config   subscriptionConfig `json:"config"`
}

type subscription struct {
	ID        string             `json:"id"`
	Protocol  string             `json:"protocol"`
	Sink      string             `json:"sink"`
	Types     []string           `json:"types"`
	Config    subscriptionConfig `json:"config"`
	StartsAt  time.Time          `json:"startsAt"`
	ExpiresAt *time.Time         `json:"expiresAt,omitempty"`
	Status    string             `json:"status"`
	Mode      string             `json:"mode"`
}

// --- SIM Swap 2.2.0 (CAMARA r4.3) ---

type simSwapCheckRequest struct {
	PhoneNumber string `json:"phoneNumber"`
	MaxAge      *int   `json:"maxAge,omitempty"`
}

type simSwapCheckResponse struct {
	Swapped         bool   `json:"swapped"`
	LatestSimChange string `json:"latestSimChange,omitempty"`
	Mode            string `json:"mode"`
}

// --- Simulator control ---

type deviceLocationRequest struct {
	PhoneNumber string  `json:"phoneNumber"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

type simulateGeofenceEventRequest struct {
	SubscriptionID string `json:"subscriptionId"`
	// EventType: org.camaraproject.geofencing.v0.area-entered | area-left
	EventType string `json:"eventType"`
}

type simulateSimSwapRequest struct {
	PhoneNumber string `json:"phoneNumber"`
	Swapped     bool   `json:"swapped"`
	ChangedAt   string `json:"changedAt,omitempty"`
}

type deviceState struct {
	Latitude  float64
	Longitude float64
	UpdatedAt time.Time
}

type simSwapState struct {
	Swapped   bool
	ChangedAt time.Time
}

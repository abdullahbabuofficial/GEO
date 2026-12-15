package main

import (
	"context"
	"time"
)

// Mode labels for admin surfaces and evidence provenance.
const (
	ModeSimulator = "simulator"
	ModeProvider  = "provider"
)

// Provider is the provider-independent CAMARA adapter.
// Implementations: Simulator (local stub) and future live Provider.
//
// API pins (CAMARA r4.3):
//   - Geofencing Subscriptions 0.6.0
//   - Location Verification 3.1.0
//   - SIM Swap 2.2.0
type Provider interface {
	Mode() string
	// VerifyLocation calls Location Verification 3.1.0.
	VerifyLocation(ctx context.Context, req VerifyLocationRequest) (VerifyLocationResult, error)
	// CheckSIMSwap calls SIM Swap 2.2.0.
	CheckSIMSwap(ctx context.Context, req SIMSwapRequest) (SIMSwapResult, error)
	// CreateGeofenceSubscription creates a Geofencing Subscriptions 0.6.0 circle subscription.
	CreateGeofenceSubscription(ctx context.Context, req CreateSubscriptionRequest) (Subscription, error)
	GetGeofenceSubscription(ctx context.Context, id string) (Subscription, error)
	DeleteGeofenceSubscription(ctx context.Context, id string) error
	ListGeofenceSubscriptions(ctx context.Context) ([]Subscription, error)
}

type VerifyLocationRequest struct {
	PhoneNumber string
	Latitude    float64
	Longitude   float64
	RadiusM     float64
	MaxAgeSec   *int
}

type VerifyLocationResult struct {
	VerificationResult string // TRUE | FALSE | PARTIAL | UNKNOWN
	MatchRate          *int
	LastLocationTime   string
	Mode               string
}

type SIMSwapRequest struct {
	PhoneNumber string
	MaxAgeHours *int
}

type SIMSwapResult struct {
	Swapped         bool
	LatestSimChange string
	Mode            string
}

type CircleArea struct {
	Latitude  float64
	Longitude float64
	RadiusM   float64
}

type CreateSubscriptionRequest struct {
	PhoneNumber string
	Area        CircleArea
	SinkURL     string
	Types       []string
	ExpireAt    *time.Time
}

type Subscription struct {
	ID        string
	Sink      string
	Types     []string
	Status    string
	StartsAt  time.Time
	ExpiresAt *time.Time
	Mode      string
}

// Package confidence computes Location Trust Scores from device and carrier evidence.
package confidence

import "time"

// Status bands for a scored location sample.
type Status string

const (
	StatusHigh        Status = "High"        // 90–100
	StatusGood        Status = "Good"        // 70–89
	StatusUncertain   Status = "Uncertain"   // 40–69
	StatusSignificant Status = "Significant" // 0–39 (significant concern)
	StatusUnknown     Status = "Unknown"     // insufficient evidence / null score
)

// EvidenceKind classifies an evidence item attached to a trust result.
type EvidenceKind string

const (
	EvidenceAccuracy             EvidenceKind = "accuracy"
	EvidenceFreshness            EvidenceKind = "freshness"
	EvidenceMockFlag             EvidenceKind = "mock_flag"
	EvidenceIntegrity            EvidenceKind = "integrity"
	EvidenceNetworkVerification  EvidenceKind = "network_verification"
	EvidenceSIMSwap              EvidenceKind = "sim_swap"
	EvidenceTimestampConsistency EvidenceKind = "timestamp_consistency"
)

// EvidenceItem is a single scored or observed signal.
type EvidenceItem struct {
	Kind    EvidenceKind `json:"kind"`
	Present bool         `json:"present"`
	Value   string       `json:"value,omitempty"`
	Weight  float64      `json:"weight"`
	Impact  float64      `json:"impact"` // negative = penalty applied
	Note    string       `json:"note,omitempty"`
}

// Input is the evidence bundle for one location trust evaluation.
// Carrier/network fields are optional; absence must not imply spoofing.
type Input struct {
	// AccuracyM is horizontal accuracy in meters when known.
	AccuracyM *float64 `json:"accuracy_m,omitempty"`

	// ObservedAt is the device-reported fix time.
	ObservedAt *time.Time `json:"observed_at,omitempty"`

	// ReceivedAt is when the ingest gateway accepted the sample (defaults to now).
	ReceivedAt *time.Time `json:"received_at,omitempty"`

	// Mocked is true when the OS/API reports a mock location provider.
	Mocked *bool `json:"mocked,omitempty"`

	// IntegrityOK is false when attestation / Play Integrity / DeviceCheck fails.
	// Nil means integrity was not evaluated.
	IntegrityOK *bool `json:"integrity_ok,omitempty"`

	// NetworkAgreement is true when carrier location agrees with the device fix,
	// false when it disagrees. Nil means carrier verification was not available.
	NetworkAgreement *bool `json:"network_agreement,omitempty"`

	// RecentSIMSwap is true when a SIM swap was detected in a contextual window.
	// Nil means SIM-swap signal was not available (not an accusation).
	RecentSIMSwap *bool `json:"recent_sim_swap,omitempty"`

	// TimestampConsistent is false when device clock / monotonic skew is detected.
	// Nil means the check was not performed.
	TimestampConsistent *bool `json:"timestamp_consistent,omitempty"`
}

// Result is the Location Trust Score output contract.
type Result struct {
	// Score is 0–100, or nil when Status is Unknown.
	Score *int `json:"score"`

	Status          Status         `json:"status"`
	Coverage        float64        `json:"coverage"` // 0–1 fraction of evidence classes present
	Reasons         []string       `json:"reasons"`
	Evidence        []EvidenceItem `json:"evidence"`
	RulesetVersion  string         `json:"ruleset_version"`
	At              time.Time      `json:"at"`
}

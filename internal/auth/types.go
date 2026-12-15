package auth

import (
	"time"
)

// Owner is the single human account for GEO Sentinel.
type Owner struct {
	ID                   string
	DisplayName          string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	BootstrapCompletedAt *time.Time
	ThemePreference      string
	Settings             map[string]any
}

// Credential is a stored WebAuthn/FIDO2 credential.
type Credential struct {
	ID              string
	OwnerID         string
	CredentialID    []byte
	PublicKey       []byte
	AttestationType string
	AAGUID          []byte
	SignCount       uint32
	BackupEligible  bool
	BackupState     bool
	FriendlyName    string
	CreatedAt       time.Time
	LastUsedAt      *time.Time
	RevokedAt       *time.Time
}

// RecoveryCode stores only a hash of a one-time recovery code.
type RecoveryCode struct {
	ID        string
	OwnerID   string
	CodeHash  []byte
	CreatedAt time.Time
	UsedAt    *time.Time
	ExpiresAt *time.Time
}

// Session is an authenticated browser session.
type Session struct {
	ID               string
	OwnerID          string
	TokenHash        []byte
	CreatedAt        time.Time
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	IPHash           []byte
	UserAgentHash    []byte
	StepUpExpiresAt  *time.Time
	RefreshTokenHash []byte
}

// SetupState tracks whether owner bootstrap is permanently complete.
type SetupState struct {
	Completed   bool
	CompletedAt *time.Time
}

// CeremonyKind distinguishes registration vs login WebAuthn flows.
type CeremonyKind string

const (
	CeremonyRegister  CeremonyKind = "register"
	CeremonyLogin     CeremonyKind = "login"
	CeremonyStepUp    CeremonyKind = "step_up"
	CeremonyBootstrap CeremonyKind = "bootstrap"
)

// Ceremony holds a short-lived WebAuthn challenge.
type Ceremony struct {
	ID        string
	Kind      CeremonyKind
	OwnerID   string
	Challenge []byte
	ExpiresAt time.Time
	StepUp    bool
	// ClientIP is the trusted client address that created the ceremony.
	// Empty skips the per-IP rate limit (in-process tests).
	ClientIP string
	// Authenticated is set for step-up and registration started with a session.
	// Those ceremonies use a separate budget from anonymous login and bootstrap.
	Authenticated bool
}

// DeviceStatus values for enrolled devices.
const (
	DevicePending = "pending"
	DeviceActive  = "active"
	DeviceRevoked = "revoked"
)

// Device is an enrolled tracking device.
type Device struct {
	ID                   string
	OwnerID              string
	Label                string
	Platform             string
	Status               string
	DevicePublicKey      []byte
	DeviceTokenHash      []byte // hash of one-time device credential issued at confirm
	EnrollmentSecretHash []byte
	EnrollmentTokenExp   *time.Time
	LastSeenAt           *time.Time
	CreatedAt            time.Time
	RevokedAt            *time.Time
}

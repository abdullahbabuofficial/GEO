package auth

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound          = errors.New("not found")
	ErrAlreadySetup      = errors.New("setup already completed")
	ErrInvalidBootstrap  = errors.New("invalid bootstrap token")
	ErrSetupIncomplete   = errors.New("setup not completed")
	ErrInvalidSession    = errors.New("invalid session")
	ErrSessionExpired    = errors.New("session expired")
	ErrStepUpRequired    = errors.New("admin step-up required")
	ErrInvalidRecovery   = errors.New("invalid recovery code")
	ErrCeremonyExpired   = errors.New("ceremony expired or missing")
	ErrTooManyCeremonies = errors.New("too many ceremonies")
	ErrDeviceRevoked     = errors.New("device revoked")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrInvalidEnrollment = errors.New("invalid enrollment token")
)

// Store persists auth domain state. Implementations: memory and optional Postgres.
type Store interface {
	GetSetupState(ctx context.Context) (SetupState, error)
	MarkSetupCompleted(ctx context.Context, at time.Time) error

	CreateOwner(ctx context.Context, owner Owner) error
	GetOwner(ctx context.Context) (*Owner, error)
	GetOwnerByID(ctx context.Context, id string) (*Owner, error)
	UpdateOwner(ctx context.Context, owner Owner) error

	// SaveCredential inserts a credential or replaces the row with the same ID.
	// A replacement must reject a sign count that did not increase, except when
	// both the stored and new counts are zero. The check and the write are one
	// step so two verifications cannot both commit the same counter. WP-02's
	// Postgres store should keep that compare-and-set.
	SaveCredential(ctx context.Context, cred Credential) error
	ListCredentials(ctx context.Context, ownerID string) ([]Credential, error)
	GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error)

	SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error
	ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error

	CreateSession(ctx context.Context, session Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error)
	GetSessionByID(ctx context.Context, id string) (*Session, error)
	ListSessions(ctx context.Context, ownerID string) ([]Session, error)
	RevokeSession(ctx context.Context, id string) error
	RotateSession(ctx context.Context, id string, newTokenHash, newRefreshHash []byte, expiresAt time.Time) error
	SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error

	SaveCeremony(ctx context.Context, c Ceremony) error
	TakeCeremony(ctx context.Context, id string) (*Ceremony, error)

	CreateDevice(ctx context.Context, d Device) error
	GetDevice(ctx context.Context, id string) (*Device, error)
	ListDevices(ctx context.Context, ownerID string) ([]Device, error)
	UpdateDevice(ctx context.Context, d Device) error
	GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error)
}

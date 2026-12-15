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
	ErrDeviceRevoked     = errors.New("device revoked")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrInvalidEnrollment = errors.New("invalid enrollment token")
	ErrDBUnavailable     = errors.New("database unavailable")
	// ErrConflict is a unique credential (or other) collision. HTTP maps it to 409.
	ErrConflict = errors.New("conflict")
	// ErrTooManyCeremonies is the in-process ceremony admission cap.
	ErrTooManyCeremonies = errors.New("too many ceremonies")
	// ErrRoleBypassesRLS means the runtime role is a superuser or has BYPASSRLS.
	// Startup must exit. Serving 503 would leave liveness green while a later
	// config change could connect with row level security bypassed.
	ErrRoleBypassesRLS = errors.New("runtime role bypasses row level security")
)

// Store persists auth domain state. Implementations: MemoryStore and PostgresStore.
type Store interface {
	GetSetupState(ctx context.Context) (SetupState, error)
	MarkSetupCompleted(ctx context.Context, at time.Time) error

	CreateOwner(ctx context.Context, owner Owner) error
	GetOwner(ctx context.Context) (*Owner, error)
	GetOwnerByID(ctx context.Context, id string) (*Owner, error)
	UpdateOwner(ctx context.Context, owner Owner) error

	SaveCredential(ctx context.Context, cred Credential) error
	ListCredentials(ctx context.Context, ownerID string) ([]Credential, error)
	GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error)
	UpdateCredentialSignCount(ctx context.Context, ownerID string, credentialID []byte, signCount uint32, usedAt time.Time) error

	SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error
	ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error

	CreateSession(ctx context.Context, session Session) error
	GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error)
	GetSessionByID(ctx context.Context, id string) (*Session, error)
	ListSessions(ctx context.Context, ownerID string) ([]Session, error)
	RevokeSession(ctx context.Context, id string) error
	RotateSession(ctx context.Context, id string, newTokenHash, newRefreshHash []byte, expiresAt time.Time) error
	SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error
	ClearStepUp(ctx context.Context, sessionID string) error

	SaveCeremony(ctx context.Context, c Ceremony) error
	TakeCeremony(ctx context.Context, id string) (*Ceremony, error)

	CreateDevice(ctx context.Context, d Device) error
	GetDevice(ctx context.Context, id string) (*Device, error)
	ListDevices(ctx context.Context, ownerID string) ([]Device, error)
	UpdateDevice(ctx context.Context, d Device) error
	GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error)

	UpsertConsent(ctx context.Context, c Consent) error
	GetConsent(ctx context.Context, ownerID, purpose string) (*Consent, error)
	ListConsents(ctx context.Context, ownerID string) ([]Consent, error)
	RevokeConsent(ctx context.Context, ownerID, purpose string) error
	IsConsentGranted(ctx context.Context, ownerID, purpose string) (bool, error)

	AppendAuditEvent(ctx context.Context, evt AuditEvent) (*AuditEvent, error)
	ListAuditEvents(ctx context.Context, ownerID string, limit int) ([]AuditEvent, bool, error)
}

// AuditPager provides cursor-based pagination over the owner's hash-chained audit log.
type AuditPager interface {
	ListAuditEventsPage(ctx context.Context, ownerID string, limit int, beforeID int64) (events []AuditEvent, nextCursor int64, valid bool, err error)
}

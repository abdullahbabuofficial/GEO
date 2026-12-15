package auth

import (
	"context"
	"crypto/subtle"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

func isProductionEnv() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}

// Service is the auth domain service.
type Service struct {
	Store          Store
	BootstrapToken string
	RPID           string
	RPOrigins      []string
	SessionTTL     time.Duration
	StepUpTTL      time.Duration
	CeremonyTTL    time.Duration
	CookieName     string
	// RecoveryMax and RecoveryWindow bound recovery-code attempts.
	// Zero values use 5 attempts per minute.
	RecoveryMax    int
	RecoveryWindow time.Duration

	recoveryOnce sync.Once
	recoveryGate *slidingGate
}

// NewServiceFromEnv builds a Service using environment defaults.
func NewServiceFromEnv(store Store) *Service {
	ttl := 3600 * time.Second
	if v := os.Getenv("SESSION_TTL_SECONDS"); v != "" {
		if n, err := time.ParseDuration(v + "s"); err == nil {
			ttl = n
		}
	}
	cookie := os.Getenv("SESSION_COOKIE_NAME")
	if cookie == "" {
		cookie = "geo_session"
	}
	rpid := os.Getenv("GEO_RP_ID")
	if rpid == "" {
		rpid = "localhost"
	}
	origins := []string{"https://localhost:8443"}
	if o := os.Getenv("GEO_RP_ORIGINS"); o != "" {
		origins = splitCSV(o)
	}
	return &Service{
		Store:          store,
		BootstrapToken: os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN"),
		RPID:           rpid,
		RPOrigins:      origins,
		SessionTTL:     ttl,
		StepUpTTL:      10 * time.Minute,
		CeremonyTTL:    5 * time.Minute,
		CookieName:     cookie,
	}
}

func splitCSV(s string) []string {
	parts := make([]string, 0)
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				parts = append(parts, cur)
			}
			cur = ""
			continue
		}
		if r == ' ' && cur == "" {
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		parts = append(parts, cur)
	}
	return parts
}

// SetupRequest is the one-time owner bootstrap payload.
type SetupRequest struct {
	BootstrapToken string         `json:"bootstrap_token"`
	DisplayName    string         `json:"display_name"`
	Attestation    map[string]any `json:"attestation"`
	// Optional scaffold attestation fields (accepted without full WebAuthn verify).
	CredentialID string `json:"credential_id"`
	PublicKey    string `json:"public_key"`
	FriendlyName string `json:"friendly_name"`
}

// SetupResult is returned after successful bootstrap.
type SetupResult struct {
	OwnerID       string
	SessionToken  string
	SessionID     string
	RecoveryCodes []string
	ExpiresAt     time.Time
}

// SetupStatus reports whether bootstrap is still available.
type SetupStatus struct {
	SetupRequired  bool `json:"setup_required"`
	SetupCompleted bool `json:"setup_completed"`
}

// Status returns bootstrap availability.
func (s *Service) Status(ctx context.Context) (SetupStatus, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return SetupStatus{}, err
	}
	return SetupStatus{
		SetupRequired:  !st.Completed,
		SetupCompleted: st.Completed,
	}, nil
}

// Bootstrap creates the single owner, stores a scaffold credential, recovery codes,
// marks setup permanently completed, and issues a session.
func (s *Service) Bootstrap(ctx context.Context, req SetupRequest) (*SetupResult, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if st.Completed {
		return nil, ErrAlreadySetup
	}
	// Empty bootstrap token is never valid. In production, refuse even mismatched
	// attempts the same way so setup cannot be left open without a configured secret.
	if s.BootstrapToken == "" || subtle.ConstantTimeCompare([]byte(req.BootstrapToken), []byte(s.BootstrapToken)) != 1 {
		return nil, ErrInvalidBootstrap
	}
	if isProductionEnv() && len(s.BootstrapToken) < 16 {
		return nil, ErrInvalidBootstrap
	}
	if req.DisplayName == "" {
		req.DisplayName = "Owner"
	}

	now := time.Now().UTC()
	ownerID := uuid.NewString()
	owner := Owner{
		ID:                   ownerID,
		DisplayName:          req.DisplayName,
		CreatedAt:            now,
		UpdatedAt:            now,
		BootstrapCompletedAt: &now,
		ThemePreference:      "system",
		Settings:             map[string]any{},
	}
	if err := s.Store.CreateOwner(ctx, owner); err != nil {
		return nil, err
	}

	credID := []byte(uuid.NewString())
	pubKey := []byte("scaffold-public-key")
	if req.CredentialID != "" {
		if b, err := DecodeB64(req.CredentialID); err == nil {
			credID = b
		}
	}
	if req.PublicKey != "" {
		if b, err := DecodeB64(req.PublicKey); err == nil {
			pubKey = b
		}
	}
	friendly := req.FriendlyName
	if friendly == "" {
		friendly = "Primary passkey"
	}
	cred := Credential{
		ID:              uuid.NewString(),
		OwnerID:         ownerID,
		CredentialID:    credID,
		PublicKey:       pubKey,
		AttestationType: "none",
		FriendlyName:    friendly,
		CreatedAt:       now,
	}
	if err := s.Store.SaveCredential(ctx, cred); err != nil {
		return nil, err
	}

	plainCodes, hashes, err := GenerateRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	rcs := make([]RecoveryCode, 0, len(hashes))
	for _, h := range hashes {
		rcs = append(rcs, RecoveryCode{
			ID:        uuid.NewString(),
			OwnerID:   ownerID,
			CodeHash:  h,
			CreatedAt: now,
		})
	}
	if err := s.Store.SaveRecoveryCodes(ctx, rcs); err != nil {
		return nil, err
	}

	// Permanently disable further setup before issuing session.
	if err := s.Store.MarkSetupCompleted(ctx, now); err != nil {
		return nil, err
	}

	token, hash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	_, refreshHash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	sessID := uuid.NewString()
	expires := now.Add(s.SessionTTL)
	sess := Session{
		ID:               sessID,
		OwnerID:          ownerID,
		TokenHash:        hash,
		CreatedAt:        now,
		ExpiresAt:        expires,
		RefreshTokenHash: refreshHash,
	}
	if err := s.Store.CreateSession(ctx, sess); err != nil {
		return nil, err
	}

	return &SetupResult{
		OwnerID:       ownerID,
		SessionToken:  token,
		SessionID:     sessID,
		RecoveryCodes: plainCodes,
		ExpiresAt:     expires,
	}, nil
}

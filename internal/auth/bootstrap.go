package auth

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"os"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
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

func (s *Service) validateBootstrapToken(token string) error {
	// Empty bootstrap token is never valid. In production, require minimum entropy length.
	if s.BootstrapToken == "" || subtle.ConstantTimeCompare([]byte(token), []byte(s.BootstrapToken)) != 1 {
		return ErrInvalidBootstrap
	}
	if isProductionEnv() && len(s.BootstrapToken) < 16 {
		return ErrInvalidBootstrap
	}
	return nil
}

// SetupRequest is the one-time owner bootstrap payload.
// It requires a valid bootstrap token and a cryptographically verified WebAuthn attestation
// tied to a CeremonyBootstrap ceremony created by BeginBootstrap.
type SetupRequest struct {
	BootstrapToken string          `json:"bootstrap_token"`
	CeremonyID     string          `json:"ceremony_id"`
	DisplayName    string          `json:"display_name"`
	Attestation    json.RawMessage `json:"attestation"`
	FriendlyName   string          `json:"friendly_name"`
}

// UnmarshalJSON accepts both snake_case and camelCase field names for ceremony_id / friendly_name.
func (r *SetupRequest) UnmarshalJSON(data []byte) error {
	type alias struct {
		BootstrapToken string          `json:"bootstrap_token"`
		CeremonyID     string          `json:"ceremony_id"`
		CeremonyIDAlt  string          `json:"ceremonyId"`
		DisplayName    string          `json:"display_name"`
		Attestation    json.RawMessage `json:"attestation"`
		FriendlyName   string          `json:"friendly_name"`
		FriendlyAlt    string          `json:"friendlyName"`
	}
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	r.BootstrapToken = a.BootstrapToken
	r.CeremonyID = a.CeremonyID
	if r.CeremonyID == "" {
		r.CeremonyID = a.CeremonyIDAlt
	}
	r.DisplayName = a.DisplayName
	r.Attestation = a.Attestation
	r.FriendlyName = a.FriendlyName
	if r.FriendlyName == "" {
		r.FriendlyName = a.FriendlyAlt
	}
	return nil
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

// BeginBootstrap starts the one-time WebAuthn passkey registration ceremony for owner bootstrap.
func (s *Service) BeginBootstrap(ctx context.Context, bootstrapToken, displayName string) (*PublicKeyCredentialCreationOptions, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if st.Completed {
		return nil, ErrAlreadySetup
	}
	if err := s.validateBootstrapToken(bootstrapToken); err != nil {
		return nil, err
	}
	if displayName == "" {
		displayName = "Owner"
	}
	prospectiveOwnerID := uuid.NewString()
	// Leave Ceremony.OwnerID empty (NULL in SQL) because the owner row does not exist yet;
	// the prospective owner UUID is cryptographically bound inside webauthn.SessionData.UserID.
	return s.beginCreationCeremony(ctx, CeremonyBootstrap, "", prospectiveOwnerID, displayName, nil)
}

// Bootstrap verifies the bootstrap token and WebAuthn attestation, creates the single owner,
// stores the verified credential and recovery codes, permanently marks setup completed, and issues a session.
func (s *Service) Bootstrap(ctx context.Context, req SetupRequest) (*SetupResult, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if st.Completed {
		return nil, ErrAlreadySetup
	}
	if err := s.validateBootstrapToken(req.BootstrapToken); err != nil {
		return nil, err
	}
	if req.CeremonyID == "" || len(bytes.TrimSpace(req.Attestation)) == 0 {
		return nil, ErrUnauthorized
	}

	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyBootstrap {
		return nil, ErrCeremonyExpired
	}

	var sessionData webauthn.SessionData
	if err := json.Unmarshal(c.SessionData, &sessionData); err != nil || len(sessionData.UserID) == 0 {
		return nil, ErrUnauthorized
	}
	ownerID := string(sessionData.UserID)
	if _, err := uuid.Parse(ownerID); err != nil {
		return nil, ErrUnauthorized
	}

	if req.DisplayName == "" {
		req.DisplayName = "Owner"
	}
	user := &webauthnUser{
		id:          sessionData.UserID,
		name:        req.DisplayName,
		displayName: req.DisplayName,
	}
	waCred, err := s.verifyCreationAttestationContext(ctx, user, c.SessionData, req.Attestation)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	owner := Owner{
		ID:                   ownerID,
		DisplayName:          req.DisplayName,
		CreatedAt:            now,
		UpdatedAt:            now,
		BootstrapCompletedAt: nil,
		ThemePreference:      "system",
		Settings:             map[string]any{},
	}
	if err := s.Store.CreateOwner(ctx, owner); err != nil {
		return nil, err
	}

	friendly := req.FriendlyName
	if friendly == "" {
		friendly = "Primary passkey"
	}
	attType := waCred.AttestationType
	if attType == "" {
		attType = "none"
	}
	cred := Credential{
		ID:              uuid.NewString(),
		OwnerID:         ownerID,
		CredentialID:    cloneBytes(waCred.ID),
		PublicKey:       cloneBytes(waCred.PublicKey),
		AttestationType: attType,
		AAGUID:          cloneBytes(waCred.Authenticator.AAGUID),
		SignCount:       waCred.Authenticator.SignCount,
		BackupEligible:  waCred.Flags.BackupEligible,
		BackupState:     waCred.Flags.BackupState,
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
	expires := now.Add(s.sessionTTL())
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

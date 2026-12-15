package auth

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// PublicKeyCredentialCreationOptions is a scaffold for WebAuthn registration.
type PublicKeyCredentialCreationOptions struct {
	CeremonyID       string            `json:"ceremonyId"`
	Challenge        string            `json:"challenge"`
	RP               RelyingParty      `json:"rp"`
	User             WebAuthnUser      `json:"user"`
	PubKeyCredParams []PubKeyCredParam `json:"pubKeyCredParams"`
	Timeout          int64             `json:"timeout"`
	Attestation      string            `json:"attestation"`
}

// PublicKeyCredentialRequestOptions is a scaffold for WebAuthn assertion.
type PublicKeyCredentialRequestOptions struct {
	CeremonyID       string            `json:"ceremonyId"`
	Challenge        string            `json:"challenge"`
	Timeout          int64             `json:"timeout"`
	RPID             string            `json:"rpId"`
	AllowCredentials []AllowCredential `json:"allowCredentials,omitempty"`
	UserVerification string            `json:"userVerification"`
	StepUp           bool              `json:"stepUp,omitempty"`
}

type RelyingParty struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type WebAuthnUser struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

type PubKeyCredParam struct {
	Type string `json:"type"`
	Alg  int    `json:"alg"`
}

type AllowCredential struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// BeginRegistration starts a WebAuthn registration ceremony (scaffold).
func (s *Service) BeginRegistration(ctx context.Context, ownerID string) (*PublicKeyCredentialCreationOptions, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if !st.Completed {
		return nil, ErrSetupIncomplete
	}
	owner, err := s.Store.GetOwnerByID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	raw, b64, err := NewChallenge()
	if err != nil {
		return nil, err
	}
	id := uuid.NewString()
	c := Ceremony{
		ID:        id,
		Kind:      CeremonyRegister,
		OwnerID:   ownerID,
		Challenge: raw,
		ExpiresAt: time.Now().UTC().Add(s.CeremonyTTL),
	}
	if err := s.Store.SaveCeremony(ctx, c); err != nil {
		return nil, err
	}
	return &PublicKeyCredentialCreationOptions{
		CeremonyID: id,
		Challenge:  b64,
		RP:         RelyingParty{Name: "GEO Sentinel", ID: s.RPID},
		User: WebAuthnUser{
			ID:          base64.RawURLEncoding.EncodeToString([]byte(owner.ID)),
			Name:        owner.DisplayName,
			DisplayName: owner.DisplayName,
		},
		PubKeyCredParams: []PubKeyCredParam{
			{Type: "public-key", Alg: -7},
			{Type: "public-key", Alg: -257},
		},
		Timeout:     s.CeremonyTTL.Milliseconds(),
		Attestation: "none",
	}, nil
}

// FinishRegistrationRequest completes registration (scaffold — stores credential material).
type FinishRegistrationRequest struct {
	CeremonyID   string `json:"ceremonyId"`
	CredentialID string `json:"credentialId"`
	PublicKey    string `json:"publicKey"`
	FriendlyName string `json:"friendlyName"`
}

// FinishRegistration consumes the ceremony and stores the credential.
func (s *Service) FinishRegistration(ctx context.Context, ownerID string, req FinishRegistrationRequest) (*Credential, error) {
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyRegister || c.OwnerID != ownerID {
		return nil, ErrCeremonyExpired
	}
	credID, err := DecodeB64(req.CredentialID)
	if err != nil || len(credID) == 0 {
		credID, _ = RandomBytes(32)
	}
	pub, err := DecodeB64(req.PublicKey)
	if err != nil || len(pub) == 0 {
		pub = append([]byte(nil), c.Challenge...)
	}
	name := req.FriendlyName
	if name == "" {
		name = "Passkey"
	}
	now := time.Now().UTC()
	cred := Credential{
		ID:              uuid.NewString(),
		OwnerID:         ownerID,
		CredentialID:    credID,
		PublicKey:       pub,
		AttestationType: "none",
		FriendlyName:    name,
		CreatedAt:       now,
	}
	if err := s.Store.SaveCredential(ctx, cred); err != nil {
		return nil, err
	}
	return &cred, nil
}

// BeginLogin starts a WebAuthn authentication ceremony.
func (s *Service) BeginLogin(ctx context.Context, stepUp bool) (*PublicKeyCredentialRequestOptions, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if !st.Completed {
		return nil, ErrSetupIncomplete
	}
	owner, err := s.Store.GetOwner(ctx)
	if err != nil {
		return nil, err
	}
	creds, err := s.Store.ListCredentials(ctx, owner.ID)
	if err != nil {
		return nil, err
	}
	raw, b64, err := NewChallenge()
	if err != nil {
		return nil, err
	}
	kind := CeremonyLogin
	if stepUp {
		kind = CeremonyStepUp
	}
	id := uuid.NewString()
	c := Ceremony{
		ID:        id,
		Kind:      kind,
		OwnerID:   owner.ID,
		Challenge: raw,
		ExpiresAt: time.Now().UTC().Add(s.CeremonyTTL),
		StepUp:    stepUp,
	}
	if err := s.Store.SaveCeremony(ctx, c); err != nil {
		return nil, err
	}
	allow := make([]AllowCredential, 0, len(creds))
	for _, cr := range creds {
		allow = append(allow, AllowCredential{
			Type: "public-key",
			ID:   EncodeB64(cr.CredentialID),
		})
	}
	return &PublicKeyCredentialRequestOptions{
		CeremonyID:       id,
		Challenge:        b64,
		Timeout:          s.CeremonyTTL.Milliseconds(),
		RPID:             s.RPID,
		AllowCredentials: allow,
		UserVerification: "preferred",
		StepUp:           stepUp,
	}, nil
}

// FinishLoginRequest completes login or step-up.
type FinishLoginRequest struct {
	CeremonyID   string `json:"ceremonyId"`
	CredentialID string `json:"credentialId"`
	// SessionID required for step-up binding.
	SessionID string `json:"sessionId,omitempty"`
}

// FinishLoginResult holds session issuance for login.
type FinishLoginResult struct {
	SessionToken string
	SessionID    string
	ExpiresAt    time.Time
	StepUp       bool
}

// FinishLogin verifies ceremony presence (scaffold) and issues or elevates a session.
func (s *Service) FinishLogin(ctx context.Context, req FinishLoginRequest) (*FinishLoginResult, error) {
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyLogin && c.Kind != CeremonyStepUp {
		return nil, ErrCeremonyExpired
	}

	if c.StepUp || c.Kind == CeremonyStepUp {
		if req.SessionID == "" {
			return nil, ErrInvalidSession
		}
		sess, err := s.Store.GetSessionByID(ctx, req.SessionID)
		if err != nil {
			return nil, ErrInvalidSession
		}
		if sess.RevokedAt != nil || time.Now().UTC().After(sess.ExpiresAt) {
			return nil, ErrSessionExpired
		}
		exp := time.Now().UTC().Add(s.StepUpTTL)
		if err := s.Store.SetStepUp(ctx, sess.ID, exp); err != nil {
			return nil, err
		}
		return &FinishLoginResult{
			SessionID: sess.ID,
			ExpiresAt: exp,
			StepUp:    true,
		}, nil
	}

	token, hash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	_, refreshHash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	expires := now.Add(s.SessionTTL)
	sessID := uuid.NewString()
	sess := Session{
		ID:               sessID,
		OwnerID:          c.OwnerID,
		TokenHash:        hash,
		CreatedAt:        now,
		ExpiresAt:        expires,
		RefreshTokenHash: refreshHash,
	}
	if err := s.Store.CreateSession(ctx, sess); err != nil {
		return nil, err
	}
	return &FinishLoginResult{
		SessionToken: token,
		SessionID:    sessID,
		ExpiresAt:    expires,
	}, nil
}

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
		ID:            id,
		Kind:          CeremonyRegister,
		OwnerID:       ownerID,
		Challenge:     raw,
		ExpiresAt:     time.Now().UTC().Add(s.CeremonyTTL),
		ClientIP:      ClientIPFrom(ctx),
		Authenticated: true,
	}
	if err := s.Store.SaveCeremony(ctx, c); err != nil {
		return nil, err
	}
	return s.creationOptions(id, b64, owner.ID, owner.DisplayName), nil
}

func (s *Service) creationOptions(id, challengeB64, ownerID, displayName string) *PublicKeyCredentialCreationOptions {
	return &PublicKeyCredentialCreationOptions{
		CeremonyID: id,
		Challenge:  challengeB64,
		RP:         RelyingParty{Name: "GEO Sentinel", ID: s.RPID},
		User: WebAuthnUser{
			ID:          base64.RawURLEncoding.EncodeToString([]byte(ownerID)),
			Name:        displayName,
			DisplayName: displayName,
		},
		PubKeyCredParams: []PubKeyCredParam{
			{Type: "public-key", Alg: -7},
			{Type: "public-key", Alg: -257},
		},
		Timeout:     s.CeremonyTTL.Milliseconds(),
		Attestation: "none",
	}
}

// FinishRegistrationRequest completes registration with a WebAuthn creation credential.
// CredentialID and PublicKey are ignored as proof.
type FinishRegistrationRequest struct {
	CeremonyID   string `json:"ceremonyId"`
	CredentialID string `json:"credentialId,omitempty"`
	PublicKey    string `json:"publicKey,omitempty"`
	FriendlyName string `json:"friendlyName"`
	CreationCredential
}

// FinishRegistration verifies the attestation and stores the credential.
func (s *Service) FinishRegistration(ctx context.Context, ownerID string, req FinishRegistrationRequest) (*Credential, error) {
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyRegister || c.OwnerID != ownerID {
		return nil, ErrCeremonyExpired
	}
	verified, err := s.verifyAttestation(c, req.CreationCredential)
	if err != nil {
		return nil, err
	}
	if err := s.credentialIDInUse(ctx, verified.ID); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	cred := credentialFromAttestation(ownerID, req.FriendlyName, verified, now)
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
		ID:            id,
		Kind:          kind,
		OwnerID:       owner.ID,
		Challenge:     raw,
		ExpiresAt:     time.Now().UTC().Add(s.CeremonyTTL),
		StepUp:        stepUp,
		ClientIP:      ClientIPFrom(ctx),
		Authenticated: stepUp && SessionBound(ctx),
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
// CredentialID is not proof. Step-up requires SessionFromCookie and a verified assertion.
type FinishLoginRequest struct {
	CeremonyID   string `json:"ceremonyId"`
	CredentialID string `json:"credentialId,omitempty"`
	// SessionID is the cookie session. A body value alone does not elevate step-up.
	SessionID string     `json:"sessionId,omitempty"`
	Assertion *Assertion `json:"assertion,omitempty"`
	// SessionFromCookie is set by the HTTP handler when geo_session authenticated this request.
	SessionFromCookie bool `json:"-"`
}

// FinishLoginResult holds session issuance for login.
type FinishLoginResult struct {
	SessionToken string
	SessionID    string
	ExpiresAt    time.Time
	StepUp       bool
}

// FinishLogin verifies a single-use ceremony and a WebAuthn assertion.
// Login issues one session. Step-up sets step-up on the cookie session only.
func (s *Service) FinishLogin(ctx context.Context, req FinishLoginRequest) (*FinishLoginResult, error) {
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyLogin && c.Kind != CeremonyStepUp {
		return nil, ErrCeremonyExpired
	}
	if _, ok := req.Assertion.complete(); !ok {
		return nil, ErrUnauthorized
	}

	var stepSess *Session
	if c.StepUp || c.Kind == CeremonyStepUp {
		stepSess, err = s.stepUpSession(ctx, c, req)
		if err != nil {
			return nil, err
		}
	}

	if _, err := s.verifyAssertion(ctx, c, req.Assertion); err != nil {
		return nil, err
	}

	if stepSess != nil {
		exp := time.Now().UTC().Add(s.StepUpTTL)
		if err := s.Store.SetStepUp(ctx, stepSess.ID, exp); err != nil {
			return nil, err
		}
		return &FinishLoginResult{
			SessionID: stepSess.ID,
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

// stepUpSession binds a step-up ceremony to the cookie session for the same owner.
func (s *Service) stepUpSession(ctx context.Context, c *Ceremony, req FinishLoginRequest) (*Session, error) {
	if !req.SessionFromCookie || req.SessionID == "" {
		return nil, ErrUnauthorized
	}
	sess, err := s.Store.GetSessionByID(ctx, req.SessionID)
	if err != nil {
		return nil, ErrInvalidSession
	}
	if sess.RevokedAt != nil || time.Now().UTC().After(sess.ExpiresAt) {
		return nil, ErrSessionExpired
	}
	if sess.OwnerID != c.OwnerID {
		return nil, ErrUnauthorized
	}
	return sess, nil
}

package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// PublicKeyCredentialCreationOptions is returned to browsers for navigator.credentials.create.
type PublicKeyCredentialCreationOptions struct {
	CeremonyID         string            `json:"ceremonyId"`
	Challenge          string            `json:"challenge"`
	RP                 RelyingParty      `json:"rp"`
	User               WebAuthnUser      `json:"user"`
	PubKeyCredParams   []PubKeyCredParam `json:"pubKeyCredParams"`
	Timeout            int64             `json:"timeout"`
	Attestation        string            `json:"attestation"`
	ExcludeCredentials []AllowCredential `json:"excludeCredentials,omitempty"`
}

// PublicKeyCredentialRequestOptions is returned to browsers for navigator.credentials.get.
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

type webauthnUser struct {
	id          []byte
	name        string
	displayName string
	credentials []webauthn.Credential
}

func (u *webauthnUser) WebAuthnID() []byte                         { return u.id }
func (u *webauthnUser) WebAuthnName() string                       { return u.name }
func (u *webauthnUser) WebAuthnDisplayName() string                { return u.displayName }
func (u *webauthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func toWebAuthnCredentials(creds []Credential) []webauthn.Credential {
	out := make([]webauthn.Credential, 0, len(creds))
	for _, cr := range creds {
		if cr.RevokedAt != nil {
			continue
		}
		out = append(out, webauthn.Credential{
			ID:              cloneBytes(cr.CredentialID),
			PublicKey:       cloneBytes(cr.PublicKey),
			AttestationType: cr.AttestationType,
			Flags: webauthn.CredentialFlags{
				BackupEligible: cr.BackupEligible,
				BackupState:    cr.BackupState,
			},
			Authenticator: webauthn.Authenticator{
				AAGUID:    cloneBytes(cr.AAGUID),
				SignCount: cr.SignCount,
			},
		})
	}
	return out
}

func (s *Service) ceremonyTTL() time.Duration {
	if s.CeremonyTTL > 0 {
		return s.CeremonyTTL
	}
	return DefaultCeremonyTTL()
}

func (s *Service) sessionTTL() time.Duration {
	if s.SessionTTL > 0 {
		return s.SessionTTL
	}
	return DefaultSessionTTL()
}

func (s *Service) stepUpTTL() time.Duration {
	if s.StepUpTTL > 0 {
		return s.StepUpTTL
	}
	return DefaultStepUpTTL()
}

func (s *Service) newWebAuthn() (*webauthn.WebAuthn, error) {
	return s.newWebAuthnForContext(context.Background())
}

func (s *Service) newWebAuthnForContext(ctx context.Context) (*webauthn.WebAuthn, error) {
	rpID, err := s.ResolveRPIDForContext(ctx)
	if err != nil {
		return nil, err
	}
	ttl := s.ceremonyTTL()
	cfg := &webauthn.Config{
		RPDisplayName:         "GEO Sentinel",
		RPID:                  rpID,
		RPOrigins:             s.RPOrigins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			UserVerification: protocol.VerificationPreferred,
		},
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    ttl,
				TimeoutUVD: ttl,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    ttl,
				TimeoutUVD: ttl,
			},
		},
	}
	w, err := webauthn.New(cfg)
	if err != nil {
		return nil, ErrUnauthorized
	}
	return w, nil
}

func (s *Service) beginCreationCeremony(
	ctx context.Context,
	kind CeremonyKind,
	ceremonyOwnerID string,
	userID string,
	displayName string,
	existingCreds []Credential,
) (*PublicKeyCredentialCreationOptions, error) {
	w, err := s.newWebAuthnForContext(ctx)
	if err != nil {
		return nil, err
	}
	waCreds := toWebAuthnCredentials(existingCreds)
	user := &webauthnUser{
		id:          []byte(userID),
		name:        displayName,
		displayName: displayName,
		credentials: waCreds,
	}

	opts := make([]webauthn.RegistrationOption, 0, 2)
	opts = append(opts, webauthn.WithConveyancePreference(protocol.PreferNoAttestation))
	if len(waCreds) > 0 {
		exclusions := make([]protocol.CredentialDescriptor, 0, len(waCreds))
		for _, cr := range waCreds {
			exclusions = append(exclusions, cr.Descriptor())
		}
		opts = append(opts, webauthn.WithExclusions(exclusions))
	}

	creation, sessionData, err := w.BeginRegistration(user, opts...)
	if err != nil {
		return nil, err
	}
	sessionJSON, err := json.Marshal(sessionData)
	if err != nil {
		return nil, err
	}

	rawChallenge := []byte(creation.Response.Challenge)
	id := uuid.NewString()
	expiresAt := time.Now().UTC().Add(s.ceremonyTTL())
	c := Ceremony{
		ID:            id,
		Kind:          kind,
		OwnerID:       ceremonyOwnerID,
		Challenge:     rawChallenge,
		SessionData:   sessionJSON,
		ExpiresAt:     expiresAt,
		ClientIP:      ClientIPFrom(ctx),
		Authenticated: kind == CeremonyRegister,
	}
	if err := s.Store.SaveCeremony(ctx, c); err != nil {
		return nil, err
	}

	params := make([]PubKeyCredParam, 0, len(creation.Response.Parameters))
	for _, p := range creation.Response.Parameters {
		params = append(params, PubKeyCredParam{
			Type: string(p.Type),
			Alg:  int(p.Algorithm),
		})
	}
	if len(params) == 0 {
		params = []PubKeyCredParam{
			{Type: "public-key", Alg: -7},
			{Type: "public-key", Alg: -257},
		}
	}

	exclude := make([]AllowCredential, 0, len(creation.Response.CredentialExcludeList))
	for _, ex := range creation.Response.CredentialExcludeList {
		exclude = append(exclude, AllowCredential{
			Type: string(ex.Type),
			ID:   EncodeB64(ex.CredentialID),
		})
	}

	att := string(creation.Response.Attestation)
	if att == "" {
		att = "none"
	}

	return &PublicKeyCredentialCreationOptions{
		CeremonyID: id,
		Challenge:  sessionData.Challenge,
		RP: RelyingParty{
			Name: creation.Response.RelyingParty.Name,
			ID:   creation.Response.RelyingParty.ID,
		},
		User: WebAuthnUser{
			ID:          base64.RawURLEncoding.EncodeToString([]byte(userID)),
			Name:        displayName,
			DisplayName: displayName,
		},
		PubKeyCredParams:   params,
		Timeout:            int64(creation.Response.Timeout),
		Attestation:        att,
		ExcludeCredentials: exclude,
	}, nil
}

func (s *Service) verifyCreationAttestation(user *webauthnUser, sessionJSON []byte, attestationJSON json.RawMessage) (*webauthn.Credential, error) {
	return s.verifyCreationAttestationContext(context.Background(), user, sessionJSON, attestationJSON)
}

func (s *Service) verifyCreationAttestationContext(ctx context.Context, user *webauthnUser, sessionJSON []byte, attestationJSON json.RawMessage) (*webauthn.Credential, error) {
	if len(bytes.TrimSpace(attestationJSON)) == 0 {
		return nil, ErrUnauthorized
	}
	var sessionData webauthn.SessionData
	if err := json.Unmarshal(sessionJSON, &sessionData); err != nil || sessionData.Challenge == "" {
		return nil, ErrUnauthorized
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(attestationJSON)
	if err != nil {
		return nil, ErrUnauthorized
	}
	if parsed.Response.CollectedClientData.CrossOrigin {
		return nil, ErrUnauthorized
	}
	w, err := s.newWebAuthnForContext(ctx)
	if err != nil {
		return nil, ErrUnauthorized
	}
	waCred, err := w.CreateCredential(user, sessionData, parsed)
	if err != nil {
		return nil, ErrUnauthorized
	}
	if err := validateCredentialPublicKey(waCred.PublicKey); err != nil {
		return nil, ErrUnauthorized
	}
	if !parsed.Response.AttestationObject.AuthData.Flags.HasUserPresent() {
		return nil, ErrUnauthorized
	}
	if len(waCred.ID) == 0 || len(waCred.PublicKey) == 0 {
		return nil, ErrUnauthorized
	}
	return waCred, nil
}

// BeginRegistration starts a cryptographically-backed WebAuthn registration ceremony for the owner.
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
	creds, err := s.Store.ListCredentials(ctx, owner.ID)
	if err != nil {
		return nil, err
	}
	return s.beginCreationCeremony(ctx, CeremonyRegister, owner.ID, owner.ID, owner.DisplayName, creds)
}

// FinishRegistrationRequest completes WebAuthn registration with a browser attestation response.
type FinishRegistrationRequest struct {
	CeremonyID   string          `json:"ceremonyId"`
	Attestation  json.RawMessage `json:"attestation"`
	FriendlyName string          `json:"friendlyName"`
}

// FinishRegistration consumes the ceremony, verifies the WebAuthn attestation, and stores the credential.
func (s *Service) FinishRegistration(ctx context.Context, ownerID string, req FinishRegistrationRequest) (*Credential, error) {
	if req.CeremonyID == "" {
		return nil, ErrCeremonyExpired
	}
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyRegister || c.OwnerID != ownerID {
		return nil, ErrCeremonyExpired
	}
	owner, err := s.Store.GetOwnerByID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	user := &webauthnUser{
		id:          []byte(owner.ID),
		name:        owner.DisplayName,
		displayName: owner.DisplayName,
	}
	waCred, err := s.verifyCreationAttestationContext(ctx, user, c.SessionData, req.Attestation)
	if err != nil {
		return nil, err
	}

	name := req.FriendlyName
	if name == "" {
		name = "Passkey"
	}
	attType := waCred.AttestationType
	if attType == "" {
		attType = "none"
	}
	now := time.Now().UTC()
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
		FriendlyName:    name,
		CreatedAt:       now,
	}
	if err := s.Store.SaveCredential(ctx, cred); err != nil {
		return nil, err
	}
	return &cred, nil
}

// BeginLogin starts a cryptographically-backed WebAuthn authentication or admin step-up ceremony.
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
	waCreds := toWebAuthnCredentials(creds)
	if len(waCreds) == 0 {
		return nil, ErrUnauthorized
	}

	w, err := s.newWebAuthnForContext(ctx)
	if err != nil {
		return nil, err
	}
	user := &webauthnUser{
		id:          []byte(owner.ID),
		name:        owner.DisplayName,
		displayName: owner.DisplayName,
		credentials: waCreds,
	}
	uvReq := protocol.VerificationPreferred
	if stepUp {
		uvReq = protocol.VerificationRequired
	}
	assertion, sessionData, err := w.BeginLogin(user, webauthn.WithUserVerification(uvReq))
	if err != nil {
		return nil, err
	}
	sessionJSON, err := json.Marshal(sessionData)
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
		Challenge:     []byte(assertion.Response.Challenge),
		SessionData:   sessionJSON,
		ExpiresAt:     time.Now().UTC().Add(s.ceremonyTTL()),
		StepUp:        stepUp,
		ClientIP:      ClientIPFrom(ctx),
		Authenticated: stepUp && SessionBound(ctx),
	}
	if err := s.Store.SaveCeremony(ctx, c); err != nil {
		return nil, err
	}

	allow := make([]AllowCredential, 0, len(assertion.Response.AllowedCredentials))
	for _, cr := range assertion.Response.AllowedCredentials {
		allow = append(allow, AllowCredential{
			Type: string(cr.Type),
			ID:   EncodeB64(cr.CredentialID),
		})
	}
	uv := string(assertion.Response.UserVerification)
	if uv == "" {
		uv = "preferred"
	}
	return &PublicKeyCredentialRequestOptions{
		CeremonyID:       id,
		Challenge:        sessionData.Challenge,
		Timeout:          int64(assertion.Response.Timeout),
		RPID:             assertion.Response.RelyingPartyID,
		AllowCredentials: allow,
		UserVerification: uv,
		StepUp:           stepUp,
	}, nil
}

// FinishLoginRequest completes WebAuthn login or admin step-up with a browser assertion response.
type FinishLoginRequest struct {
	CeremonyID   string          `json:"ceremonyId"`
	Assertion    json.RawMessage `json:"assertion"`
	CredentialID string          `json:"credentialId,omitempty"`
	// SessionID is required for step-up binding.
	SessionID string `json:"sessionId,omitempty"`
}

// FinishLoginResult holds session issuance or step-up elevation details.
type FinishLoginResult struct {
	SessionToken string
	SessionID    string
	ExpiresAt    time.Time
	StepUp       bool
}

// FinishLogin cryptographically verifies the WebAuthn assertion and issues or elevates a session.
func (s *Service) FinishLogin(ctx context.Context, req FinishLoginRequest) (*FinishLoginResult, error) {
	if req.CeremonyID == "" {
		return nil, ErrCeremonyExpired
	}
	c, err := s.Store.TakeCeremony(ctx, req.CeremonyID)
	if err != nil {
		return nil, err
	}
	if c.Kind != CeremonyLogin && c.Kind != CeremonyStepUp {
		return nil, ErrCeremonyExpired
	}

	isStepUp := c.StepUp || c.Kind == CeremonyStepUp
	var stepUpSess *Session
	if isStepUp {
		if req.SessionID == "" {
			return nil, ErrInvalidSession
		}
		sess, err := s.Store.GetSessionByID(ctx, req.SessionID)
		if err != nil {
			// A missing session is an auth failure. A database outage must stay
			// ErrDBUnavailable so the HTTP layer returns 503, not 401.
			if dbErr := AsUnavailable(err); errors.Is(dbErr, ErrDBUnavailable) {
				return nil, dbErr
			}
			return nil, ErrInvalidSession
		}
		if sess.OwnerID != c.OwnerID {
			return nil, ErrUnauthorized
		}
		if sess.RevokedAt != nil || time.Now().UTC().After(sess.ExpiresAt) {
			return nil, ErrSessionExpired
		}
		stepUpSess = sess
	}

	if len(bytes.TrimSpace(req.Assertion)) == 0 {
		return nil, ErrUnauthorized
	}
	var sessionData webauthn.SessionData
	if err := json.Unmarshal(c.SessionData, &sessionData); err != nil || sessionData.Challenge == "" {
		return nil, ErrUnauthorized
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(req.Assertion)
	if err != nil {
		return nil, ErrUnauthorized
	}
	if parsed.Response.CollectedClientData.CrossOrigin {
		return nil, ErrUnauthorized
	}

	owner, err := s.Store.GetOwnerByID(ctx, c.OwnerID)
	if err != nil {
		return nil, lookupAuthErr(err)
	}
	creds, err := s.Store.ListCredentials(ctx, c.OwnerID)
	if err != nil {
		return nil, err
	}
	var matchedCred *Credential
	for i := range creds {
		if creds[i].RevokedAt == nil && bytes.Equal(creds[i].CredentialID, parsed.RawID) {
			matchedCred = &creds[i]
			break
		}
	}
	if matchedCred == nil {
		return nil, ErrUnauthorized
	}

	w, err := s.newWebAuthnForContext(ctx)
	if err != nil {
		return nil, ErrUnauthorized
	}
	user := &webauthnUser{
		id:          []byte(owner.ID),
		name:        owner.DisplayName,
		displayName: owner.DisplayName,
		credentials: toWebAuthnCredentials(creds),
	}
	waCred, err := w.ValidateLogin(user, sessionData, parsed)
	if err != nil {
		return nil, ErrUnauthorized
	}
	if !parsed.Response.AuthenticatorData.Flags.HasUserPresent() {
		return nil, ErrUnauthorized
	}

	newSignCount := parsed.Response.AuthenticatorData.Counter
	if (matchedCred.SignCount > 0 && newSignCount <= matchedCred.SignCount) || waCred.Authenticator.CloneWarning {
		return nil, ErrUnauthorized
	}

	now := time.Now().UTC()
	if err := s.Store.UpdateCredentialSignCount(ctx, c.OwnerID, matchedCred.CredentialID, newSignCount, now); err != nil {
		return nil, err
	}

	if isStepUp {
		exp := now.Add(s.stepUpTTL())
		if err := s.Store.SetStepUp(ctx, stepUpSess.ID, exp); err != nil {
			return nil, err
		}
		return &FinishLoginResult{
			SessionID: stepUpSess.ID,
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
	expires := now.Add(s.sessionTTL())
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

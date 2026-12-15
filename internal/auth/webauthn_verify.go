package auth

import (
	"bytes"
	"context"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/google/uuid"
)

// Assertion is the authenticator assertion the client sends with ceremonyId.
// Fields are base64url. A nested WebAuthn `response` object is also accepted.
type Assertion struct {
	ID                string             `json:"id"`
	RawID             string             `json:"rawId"`
	Type              string             `json:"type"`
	ClientDataJSON    string             `json:"clientDataJSON"`
	AuthenticatorData string             `json:"authenticatorData"`
	Signature         string             `json:"signature"`
	UserHandle        string             `json:"userHandle,omitempty"`
	Response          *AssertionResponse `json:"response,omitempty"`
}

// AssertionResponse is the browser's nested authenticator assertion.
type AssertionResponse struct {
	ClientDataJSON    string `json:"clientDataJSON"`
	AuthenticatorData string `json:"authenticatorData"`
	Signature         string `json:"signature"`
	UserHandle        string `json:"userHandle,omitempty"`
}

// CreationResponse is the browser's nested authenticator attestation.
type CreationResponse struct {
	ClientDataJSON    string `json:"clientDataJSON"`
	AttestationObject string `json:"attestationObject"`
}

// CreationCredential is a WebAuthn create() result. A raw publicKey string is not a credential.
type CreationCredential struct {
	ID                string            `json:"id"`
	RawID             string            `json:"rawId"`
	Type              string            `json:"type"`
	ClientDataJSON    string            `json:"clientDataJSON,omitempty"`
	AttestationObject string            `json:"attestationObject,omitempty"`
	Response          *CreationResponse `json:"response,omitempty"`
}

func (a *Assertion) complete() (Assertion, bool) {
	if a == nil {
		return Assertion{}, false
	}
	out := *a
	if out.Response != nil {
		if out.ClientDataJSON == "" {
			out.ClientDataJSON = out.Response.ClientDataJSON
		}
		if out.AuthenticatorData == "" {
			out.AuthenticatorData = out.Response.AuthenticatorData
		}
		if out.Signature == "" {
			out.Signature = out.Response.Signature
		}
		if out.UserHandle == "" {
			out.UserHandle = out.Response.UserHandle
		}
	}
	if out.ID == "" {
		out.ID = out.RawID
	}
	if out.RawID == "" {
		out.RawID = out.ID
	}
	if out.Type == "" {
		out.Type = "public-key"
	}
	if out.ID == "" || out.RawID == "" || out.ClientDataJSON == "" || out.AuthenticatorData == "" || out.Signature == "" || out.Type != "public-key" {
		return Assertion{}, false
	}
	return out, true
}

func (c CreationCredential) complete() (CreationCredential, bool) {
	out := c
	if out.Response != nil {
		if out.ClientDataJSON == "" {
			out.ClientDataJSON = out.Response.ClientDataJSON
		}
		if out.AttestationObject == "" {
			out.AttestationObject = out.Response.AttestationObject
		}
	}
	if out.ID == "" {
		out.ID = out.RawID
	}
	if out.RawID == "" {
		out.RawID = out.ID
	}
	if out.Type == "" {
		out.Type = "public-key"
	}
	if out.ID == "" || out.RawID == "" || out.ClientDataJSON == "" || out.AttestationObject == "" || out.Type != "public-key" {
		return CreationCredential{}, false
	}
	return out, true
}

type waUser struct {
	id    []byte
	name  string
	creds []webauthn.Credential
}

func (u waUser) WebAuthnID() []byte                         { return u.id }
func (u waUser) WebAuthnName() string                       { return u.name }
func (u waUser) WebAuthnDisplayName() string                { return u.name }
func (u waUser) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func (s *Service) wa() (*webauthn.WebAuthn, error) {
	if strings.TrimSpace(s.RPID) == "" || len(s.RPOrigins) == 0 {
		return nil, ErrUnauthorized
	}
	return webauthn.New(&webauthn.Config{
		RPID:                        s.RPID,
		RPDisplayName:               "GEO Sentinel",
		RPOrigins:                   append([]string(nil), s.RPOrigins...),
		AttestationPreference:       protocol.PreferNoAttestation,
		RPTopOriginVerificationMode: protocol.TopOriginIgnoreVerificationMode,
	})
}

func (s *Service) sessionData(c *Ceremony, allowed [][]byte) webauthn.SessionData {
	return webauthn.SessionData{
		Challenge:            EncodeB64(c.Challenge),
		RelyingPartyID:       s.RPID,
		UserID:               []byte(c.OwnerID),
		AllowedCredentialIDs: allowed,
		Expires:              c.ExpiresAt,
		UserVerification:     protocol.VerificationPreferred,
	}
}

func (s *Service) verifyAssertion(ctx context.Context, c *Ceremony, raw *Assertion) (*Credential, error) {
	assertion, ok := raw.complete()
	if !ok {
		return nil, ErrUnauthorized
	}
	parsed, err := parseAssertion(assertion)
	if err != nil {
		return nil, unauthorized(err)
	}
	if parsed.Response.CollectedClientData.CrossOrigin {
		return nil, ErrUnauthorized
	}
	creds, err := s.Store.ListCredentials(ctx, c.OwnerID)
	if err != nil {
		return nil, err
	}
	allowed := make([][]byte, 0, len(creds))
	waCreds := make([]webauthn.Credential, 0, len(creds))
	for _, cred := range creds {
		if cred.RevokedAt != nil {
			continue
		}
		allowed = append(allowed, append([]byte(nil), cred.CredentialID...))
		waCreds = append(waCreds, toWACredential(cred))
	}
	ownerName := "Owner"
	if owner, err := s.Store.GetOwnerByID(ctx, c.OwnerID); err == nil && owner.DisplayName != "" {
		ownerName = owner.DisplayName
	}
	wa, err := s.wa()
	if err != nil {
		return nil, err
	}
	user := waUser{id: []byte(c.OwnerID), name: ownerName, creds: waCreds}
	verified, err := wa.ValidateLogin(user, s.sessionData(c, allowed), parsed)
	if err != nil {
		return nil, unauthorized(err)
	}
	if verified.Authenticator.CloneWarning {
		return nil, ErrUnauthorized
	}
	var matched *Credential
	for i := range creds {
		if bytes.Equal(creds[i].CredentialID, verified.ID) {
			matched = &creds[i]
			break
		}
	}
	if matched == nil {
		return nil, ErrUnauthorized
	}
	now := time.Now().UTC()
	matched.SignCount = verified.Authenticator.SignCount
	matched.BackupEligible = verified.Flags.BackupEligible
	matched.BackupState = verified.Flags.BackupState
	matched.LastUsedAt = &now
	if err := s.Store.SaveCredential(ctx, *matched); err != nil {
		return nil, err
	}
	return matched, nil
}

func (s *Service) verifyAttestation(c *Ceremony, cred CreationCredential) (*webauthn.Credential, error) {
	done, ok := cred.complete()
	if !ok {
		return nil, ErrUnauthorized
	}
	parsed, err := parseCreation(done)
	if err != nil {
		return nil, unauthorized(err)
	}
	if parsed.Response.CollectedClientData.CrossOrigin {
		return nil, ErrUnauthorized
	}
	wa, err := s.wa()
	if err != nil {
		return nil, err
	}
	user := waUser{id: []byte(c.OwnerID), name: "Owner"}
	verified, err := wa.CreateCredential(user, s.sessionData(c, nil), parsed)
	if err != nil {
		return nil, unauthorized(err)
	}
	if len(verified.ID) == 0 || len(verified.PublicKey) == 0 {
		return nil, ErrUnauthorized
	}
	if err := validateCredentialPublicKey(verified.PublicKey); err != nil {
		return nil, ErrUnauthorized
	}
	return verified, nil
}

// validateCredentialPublicKey accepts only the algorithms advertised in
// creation options: ES256 (-7) and RS256 (-257). The COSE key must be a real
// point or modulus. "none" attestation does not check this on its own.
func validateCredentialPublicKey(pub []byte) error {
	key, err := webauthncose.ParsePublicKey(pub)
	if err != nil {
		return ErrUnauthorized
	}
	switch k := key.(type) {
	case webauthncose.EC2PublicKeyData:
		if k.Algorithm != -7 || k.Curve != 1 || len(k.XCoord) != 32 || len(k.YCoord) != 32 {
			return ErrUnauthorized
		}
		x := new(big.Int).SetBytes(k.XCoord)
		y := new(big.Int).SetBytes(k.YCoord)
		if !elliptic.P256().IsOnCurve(x, y) {
			return ErrUnauthorized
		}
	case webauthncose.RSAPublicKeyData:
		if k.Algorithm != -257 || len(k.Modulus) < 256 || len(k.Exponent) == 0 {
			return ErrUnauthorized
		}
	default:
		return ErrUnauthorized
	}
	return nil
}

func credentialFromAttestation(ownerID, friendly string, verified *webauthn.Credential, now time.Time) Credential {
	if friendly == "" {
		friendly = "Passkey"
	}
	return Credential{
		ID:              uuid.NewString(),
		OwnerID:         ownerID,
		CredentialID:    append([]byte(nil), verified.ID...),
		PublicKey:       append([]byte(nil), verified.PublicKey...),
		AttestationType: verified.AttestationType,
		AAGUID:          append([]byte(nil), verified.Authenticator.AAGUID...),
		SignCount:       verified.Authenticator.SignCount,
		BackupEligible:  verified.Flags.BackupEligible,
		BackupState:     verified.Flags.BackupState,
		FriendlyName:    friendly,
		CreatedAt:       now,
	}
}

func (s *Service) credentialIDInUse(ctx context.Context, credentialID []byte) error {
	existing, err := s.Store.GetCredentialByCredentialID(ctx, credentialID)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if existing != nil {
		return ErrUnauthorized
	}
	return nil
}

func toWACredential(c Credential) webauthn.Credential {
	return webauthn.Credential{
		ID:              append([]byte(nil), c.CredentialID...),
		PublicKey:       append([]byte(nil), c.PublicKey...),
		AttestationType: c.AttestationType,
		Flags: webauthn.CredentialFlags{
			BackupEligible: c.BackupEligible,
			BackupState:    c.BackupState,
		},
		Authenticator: webauthn.Authenticator{
			AAGUID:    append([]byte(nil), c.AAGUID...),
			SignCount: c.SignCount,
		},
	}
}

func parseAssertion(a Assertion) (*protocol.ParsedCredentialAssertionData, error) {
	id, err := normalizeB64URL(a.ID)
	if err != nil {
		return nil, err
	}
	rawID, err := normalizeB64URL(a.RawID)
	if err != nil {
		return nil, err
	}
	clientData, err := normalizeB64URL(a.ClientDataJSON)
	if err != nil {
		return nil, err
	}
	authData, err := normalizeB64URL(a.AuthenticatorData)
	if err != nil {
		return nil, err
	}
	sig, err := normalizeB64URL(a.Signature)
	if err != nil {
		return nil, err
	}
	response := map[string]string{
		"clientDataJSON":    clientData,
		"authenticatorData": authData,
		"signature":         sig,
	}
	if a.UserHandle != "" {
		uh, err := normalizeB64URL(a.UserHandle)
		if err != nil {
			return nil, err
		}
		response["userHandle"] = uh
	}
	payload := map[string]any{
		"id":       id,
		"rawId":    rawID,
		"type":     a.Type,
		"response": response,
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return protocol.ParseCredentialRequestResponseBytes(buf)
}

func parseCreation(c CreationCredential) (*protocol.ParsedCredentialCreationData, error) {
	id, err := normalizeB64URL(c.ID)
	if err != nil {
		return nil, err
	}
	rawID, err := normalizeB64URL(c.RawID)
	if err != nil {
		return nil, err
	}
	clientData, err := normalizeB64URL(c.ClientDataJSON)
	if err != nil {
		return nil, err
	}
	attObj, err := normalizeB64URL(c.AttestationObject)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"id":    id,
		"rawId": rawID,
		"type":  c.Type,
		"response": map[string]string{
			"clientDataJSON":    clientData,
			"attestationObject": attObj,
		},
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return protocol.ParseCredentialCreationResponseBytes(buf)
}

func normalizeB64URL(s string) (string, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	s = strings.ReplaceAll(s, "+", "-")
	s = strings.ReplaceAll(s, "/", "_")
	if s == "" {
		return "", ErrUnauthorized
	}
	if _, err := base64.RawURLEncoding.DecodeString(s); err != nil {
		return "", err
	}
	return s, nil
}

func unauthorized(err error) error {
	if err == nil || errors.Is(err, ErrUnauthorized) {
		return ErrUnauthorized
	}
	return errors.Join(ErrUnauthorized, err)
}

package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

// SoftwareAuthenticator is an in-process ECDSA P-256 FIDO2/WebAuthn authenticator
// that produces genuine W3C WebAuthn attestation objects and cryptographic assertions
// for automated tests across internal/auth and service handler packages.
type SoftwareAuthenticator struct {
	RPID           string
	Origin         string
	CredentialID   []byte
	PrivateKey     *ecdsa.PrivateKey
	SignCount      uint32
	AAGUID         []byte
	UserPresent    bool
	UserVerified   bool
	BackupEligible bool
	BackupState    bool
	// CrossOrigin is written into clientDataJSON. Browsers set it for iframe ceremonies.
	CrossOrigin bool
}

// NewSoftwareAuthenticator generates a fresh ECDSA P-256 software authenticator.
func NewSoftwareAuthenticator(rpID, origin string) (*SoftwareAuthenticator, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ecdsa key: %w", err)
	}
	credID, err := RandomBytes(32)
	if err != nil {
		return nil, fmt.Errorf("generate credential id: %w", err)
	}
	aaguid, err := RandomBytes(16)
	if err != nil {
		return nil, fmt.Errorf("generate aaguid: %w", err)
	}
	return &SoftwareAuthenticator{
		RPID:         rpID,
		Origin:       origin,
		CredentialID: credID,
		PrivateKey:   priv,
		SignCount:    0,
		AAGUID:       aaguid,
		UserPresent:  true,
		UserVerified: true,
	}, nil
}

// NewTestAuthenticator is a testing convenience wrapper around NewSoftwareAuthenticator.
func NewTestAuthenticator(t testing.TB, rpID, origin string) *SoftwareAuthenticator {
	t.Helper()
	a, err := NewSoftwareAuthenticator(rpID, origin)
	if err != nil {
		t.Fatalf("NewSoftwareAuthenticator: %v", err)
	}
	return a
}

func (a *SoftwareAuthenticator) authFlags(includeAttestedData bool) byte {
	var flags byte
	if a.UserPresent {
		flags |= 0x01 // UP
	}
	if a.UserVerified {
		flags |= 0x04 // UV
	}
	if a.BackupEligible {
		flags |= 0x08 // BE
	}
	if a.BackupState {
		flags |= 0x10 // BS
	}
	if includeAttestedData {
		flags |= 0x40 // AT
	}
	return flags
}

// CreateAttestationWithCOSE builds a fmt="none" attestation using coseKey as the
// credential public key. Callers use it to prove weak keys are rejected.
func (a *SoftwareAuthenticator) CreateAttestationWithCOSE(challenge string, coseKey []byte) (json.RawMessage, error) {
	return a.createAttestation(challenge, coseKey)
}

// CreateAttestation builds a genuine WebAuthn CredentialCreationResponse JSON payload
// with fmt="none" and a COSE ES256 (P-256) public key for the given base64url challenge.
func (a *SoftwareAuthenticator) CreateAttestation(challenge string) (json.RawMessage, error) {
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	a.PrivateKey.PublicKey.X.FillBytes(xBytes)
	a.PrivateKey.PublicKey.Y.FillBytes(yBytes)
	coseKey := webauthncose.EC2PublicKeyData{
		PublicKeyData: webauthncose.PublicKeyData{
			KeyType:   int64(webauthncose.EllipticKey),
			Algorithm: int64(webauthncose.AlgES256),
		},
		Curve:  int64(webauthncose.P256),
		XCoord: xBytes,
		YCoord: yBytes,
	}
	coseBytes, err := webauthncbor.Marshal(coseKey)
	if err != nil {
		return nil, fmt.Errorf("marshal cose key: %w", err)
	}
	return a.createAttestation(challenge, coseBytes)
}

func (a *SoftwareAuthenticator) createAttestation(challenge string, coseBytes []byte) (json.RawMessage, error) {
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challenge,
		"origin":      a.Origin,
		"crossOrigin": a.CrossOrigin,
	})
	if err != nil {
		return nil, err
	}

	rpHash := sha256.Sum256([]byte(a.RPID))
	aaguid := a.AAGUID
	if len(aaguid) != 16 {
		aaguid = make([]byte, 16)
	}

	authData := make([]byte, 0, 32+1+4+16+2+len(a.CredentialID)+len(coseBytes))
	authData = append(authData, rpHash[:]...)
	authData = append(authData, a.authFlags(true))
	var counterBuf [4]byte
	binary.BigEndian.PutUint32(counterBuf[:], a.SignCount)
	authData = append(authData, counterBuf[:]...)
	authData = append(authData, aaguid...)
	var credLenBuf [2]byte
	binary.BigEndian.PutUint16(credLenBuf[:], uint16(len(a.CredentialID)))
	authData = append(authData, credLenBuf[:]...)
	authData = append(authData, a.CredentialID...)
	authData = append(authData, coseBytes...)

	attObj, err := webauthncbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal attestation object: %w", err)
	}

	idB64 := EncodeB64(a.CredentialID)
	payload, err := json.Marshal(map[string]any{
		"id":    idB64,
		"rawId": idB64,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    EncodeB64(clientData),
			"attestationObject": EncodeB64(attObj),
		},
	})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(payload), nil
}

// CreateAssertion increments SignCount and builds a signed WebAuthn CredentialAssertionResponse JSON payload.
func (a *SoftwareAuthenticator) CreateAssertion(challenge string, userHandle []byte) (json.RawMessage, error) {
	a.SignCount++
	return a.CreateAssertionWithSignCount(challenge, userHandle, a.SignCount)
}

// CreateAssertionWithSignCount builds a signed WebAuthn CredentialAssertionResponse JSON payload
// using an explicit signCount (useful for testing monotonic counter and clone detection).
func (a *SoftwareAuthenticator) CreateAssertionWithSignCount(challenge string, userHandle []byte, signCount uint32) (json.RawMessage, error) {
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   challenge,
		"origin":      a.Origin,
		"crossOrigin": a.CrossOrigin,
	})
	if err != nil {
		return nil, err
	}

	rpHash := sha256.Sum256([]byte(a.RPID))
	authData := make([]byte, 0, 32+1+4)
	authData = append(authData, rpHash[:]...)
	authData = append(authData, a.authFlags(false))
	var counterBuf [4]byte
	binary.BigEndian.PutUint32(counterBuf[:], signCount)
	authData = append(authData, counterBuf[:]...)

	clientDataHash := sha256.Sum256(clientData)
	signedData := make([]byte, 0, len(authData)+len(clientDataHash))
	signedData = append(signedData, authData...)
	signedData = append(signedData, clientDataHash[:]...)
	digest := sha256.Sum256(signedData)

	sig, err := ecdsa.SignASN1(rand.Reader, a.PrivateKey, digest[:])
	if err != nil {
		return nil, fmt.Errorf("sign assertion: %w", err)
	}

	resp := map[string]any{
		"clientDataJSON":    EncodeB64(clientData),
		"authenticatorData": EncodeB64(authData),
		"signature":         EncodeB64(sig),
	}
	if len(userHandle) > 0 {
		resp["userHandle"] = EncodeB64(userHandle)
	}

	idB64 := EncodeB64(a.CredentialID)
	payload, err := json.Marshal(map[string]any{
		"id":       idB64,
		"rawId":    idB64,
		"type":     "public-key",
		"response": resp,
	})
	if err != nil {
		return nil, err
	}
	return json.RawMessage(payload), nil
}

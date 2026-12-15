package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// SoftwareCeremony is the relying-party input a software authenticator needs
// to produce one attestation or assertion. Tests use it; production ceremonies
// still go through WebAuthn verification.
type SoftwareCeremony struct {
	RPID       string
	Origin     string
	Challenge  string
	UserHandle []byte
	// SignCount is written into authenticator data. Zero is a real counter value.
	SignCount uint32
	// CrossOrigin is written into clientDataJSON. Browsers set it for iframe ceremonies.
	CrossOrigin bool
	// ClientType overrides the WebAuthn clientData type. Empty uses the ceremony default.
	ClientType string
}

// SoftwareAuthenticator is an in-process ES256 passkey for tests.
// It does not skip verification; callers still submit its output to the service.
type SoftwareAuthenticator struct {
	key          *ecdsa.PrivateKey
	credentialID []byte
	userHandle   []byte
}

// NewSoftwareAuthenticator generates a P-256 credential.
func NewSoftwareAuthenticator() (*SoftwareAuthenticator, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	id, err := RandomBytes(32)
	if err != nil {
		return nil, err
	}
	return &SoftwareAuthenticator{key: key, credentialID: id}, nil
}

// CredentialID returns a copy of the credential id.
func (a *SoftwareAuthenticator) CredentialID() []byte {
	return append([]byte(nil), a.credentialID...)
}

// SetUserHandle remembers the user handle from registration options.
// Assertions include it when SoftwareCeremony.UserHandle is empty.
func (a *SoftwareAuthenticator) SetUserHandle(b []byte) {
	a.userHandle = append([]byte(nil), b...)
}

// Create returns a WebAuthn creation credential (fmt "none") for this key.
func (a *SoftwareAuthenticator) Create(c SoftwareCeremony) (CreationCredential, error) {
	authData, err := a.authenticatorData(c.RPID, c.SignCount, true)
	if err != nil {
		return CreationCredential{}, err
	}
	clientData, err := marshalClientData(ceremonyType(c, "webauthn.create"), c.Challenge, c.Origin, c.CrossOrigin)
	if err != nil {
		return CreationCredential{}, err
	}
	attObj, err := webauthncbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	if err != nil {
		return CreationCredential{}, err
	}
	id := EncodeB64(a.credentialID)
	return CreationCredential{
		ID:    id,
		RawID: id,
		Type:  "public-key",
		Response: &CreationResponse{
			ClientDataJSON:    EncodeB64(clientData),
			AttestationObject: EncodeB64(attObj),
		},
	}, nil
}

// CreatePacked returns a self-attested packed creation credential.
// validSig false signs with a different key so the self-signature does not verify.
func (a *SoftwareAuthenticator) CreatePacked(c SoftwareCeremony, validSig bool) (CreationCredential, error) {
	authData, err := a.authenticatorData(c.RPID, c.SignCount, true)
	if err != nil {
		return CreationCredential{}, err
	}
	clientData, err := marshalClientData(ceremonyType(c, "webauthn.create"), c.Challenge, c.Origin, c.CrossOrigin)
	if err != nil {
		return CreationCredential{}, err
	}
	signer := a
	if !validSig {
		other, err := NewSoftwareAuthenticator()
		if err != nil {
			return CreationCredential{}, err
		}
		signer = other
	}
	sig, err := signer.sign(authData, clientData)
	if err != nil {
		return CreationCredential{}, err
	}
	attObj, err := webauthncbor.Marshal(map[string]any{
		"fmt": "packed",
		"attStmt": map[string]any{
			"alg": int64(-7),
			"sig": sig,
		},
		"authData": authData,
	})
	if err != nil {
		return CreationCredential{}, err
	}
	id := EncodeB64(a.credentialID)
	return CreationCredential{
		ID:    id,
		RawID: id,
		Type:  "public-key",
		Response: &CreationResponse{
			ClientDataJSON:    EncodeB64(clientData),
			AttestationObject: EncodeB64(attObj),
		},
	}, nil
}

// Assert returns a flat WebAuthn assertion for this credential.
func (a *SoftwareAuthenticator) Assert(c SoftwareCeremony) (Assertion, error) {
	authData, err := a.authenticatorData(c.RPID, c.SignCount, false)
	if err != nil {
		return Assertion{}, err
	}
	clientData, err := marshalClientData(ceremonyType(c, "webauthn.get"), c.Challenge, c.Origin, c.CrossOrigin)
	if err != nil {
		return Assertion{}, err
	}
	sig, err := a.sign(authData, clientData)
	if err != nil {
		return Assertion{}, err
	}
	uh := c.UserHandle
	if len(uh) == 0 {
		uh = a.userHandle
	}
	id := EncodeB64(a.credentialID)
	return Assertion{
		ID:                id,
		RawID:             id,
		Type:              "public-key",
		ClientDataJSON:    EncodeB64(clientData),
		AuthenticatorData: EncodeB64(authData),
		Signature:         EncodeB64(sig),
		UserHandle:        EncodeB64(uh),
	}, nil
}

func (a *SoftwareAuthenticator) sign(authData, clientDataJSON []byte) ([]byte, error) {
	clientHash := sha256.Sum256(clientDataJSON)
	payload := append(append([]byte{}, authData...), clientHash[:]...)
	digest := sha256.Sum256(payload)
	return ecdsa.SignASN1(rand.Reader, a.key, digest[:])
}

func (a *SoftwareAuthenticator) authenticatorData(rpID string, signCount uint32, attested bool) ([]byte, error) {
	rpHash := sha256.Sum256([]byte(rpID))
	flags := byte(0x01) // user present
	buf := make([]byte, 0, 128)
	buf = append(buf, rpHash[:]...)
	if attested {
		flags |= 0x40
	}
	buf = append(buf, flags)
	var counter [4]byte
	binary.BigEndian.PutUint32(counter[:], signCount)
	buf = append(buf, counter[:]...)
	if !attested {
		return buf, nil
	}
	buf = append(buf, make([]byte, 16)...) // AAGUID
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(a.credentialID)))
	buf = append(buf, idLen[:]...)
	buf = append(buf, a.credentialID...)
	coseKey, err := a.canonicalCOSE()
	if err != nil {
		return nil, err
	}
	buf = append(buf, coseKey...)
	return buf, nil
}

func (a *SoftwareAuthenticator) canonicalCOSE() ([]byte, error) {
	x := make([]byte, 32)
	y := make([]byte, 32)
	a.key.X.FillBytes(x)
	a.key.Y.FillBytes(y)
	raw, err := webauthncbor.Marshal(coseEC2Key{
		Kty: 2,  // EC2
		Alg: -7, // ES256
		Crv: 1,  // P-256
		X:   x,
		Y:   y,
	})
	if err != nil {
		return nil, err
	}
	var decoded any
	if err := webauthncbor.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	return webauthncbor.Marshal(decoded)
}

type coseEC2Key struct {
	Kty int64  `cbor:"1,keyasint"`
	Alg int64  `cbor:"3,keyasint"`
	Crv int64  `cbor:"-1,keyasint"`
	X   []byte `cbor:"-2,keyasint"`
	Y   []byte `cbor:"-3,keyasint"`
}

func ceremonyType(c SoftwareCeremony, fallback string) string {
	if c.ClientType != "" {
		return c.ClientType
	}
	return fallback
}

func marshalClientData(typ, challenge, origin string, cross bool) ([]byte, error) {
	return json.Marshal(struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}{
		Type:        typ,
		Challenge:   challenge,
		Origin:      origin,
		CrossOrigin: cross,
	})
}

package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

func TestValidateCredentialPublicKeyRejectsUnsupportedMaterial(t *testing.T) {
	goodKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]byte, 32)
	y := make([]byte, 32)
	goodKey.X.FillBytes(x)
	goodKey.Y.FillBytes(y)
	if err := validateCredentialPublicKey(mustCOSE(t, coseEC2{Kty: 2, Alg: -7, Crv: 1, X: x, Y: y})); err != nil {
		t.Fatalf("ES256: %v", err)
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		raw  []byte
	}{
		{"eddsa", mustCOSE(t, coseOKP{Kty: 1, Alg: -8, Crv: 6, X: pub})},
		{"alg 0", mustCOSE(t, coseEC2{Kty: 2, Alg: 0, Crv: 1, X: x, Y: y})},
		{"short", mustCOSE(t, coseEC2{Kty: 2, Alg: -7, Crv: 1, X: []byte{1}, Y: []byte{2}})},
		{"off curve", mustCOSE(t, coseEC2{Kty: 2, Alg: -7, Crv: 1, X: make([]byte, 32), Y: make([]byte, 32)})},
		{"text", mustCOSE(t, "not-a-cose-key")},
	}
	for _, tc := range cases {
		if err := validateCredentialPublicKey(tc.raw); err == nil {
			t.Fatalf("%s was accepted", tc.name)
		}
	}
}

func TestFinishRegistrationRejectsNoneAttestationWeakKeys(t *testing.T) {
	ctx := context.Background()
	svc := &Service{
		Store:          NewMemoryStore(),
		BootstrapToken: "test-bootstrap-token-abcdef",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost:5173"},
		SessionTTL:     DefaultSessionTTL(),
		StepUpTTL:      DefaultStepUpTTL(),
		CeremonyTTL:    DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
	ownerAuth := NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	opts, err := svc.BeginBootstrap(ctx, svc.BootstrapToken, "Owner")
	if err != nil {
		t.Fatal(err)
	}
	att, err := ownerAuth.CreateAttestation(opts.Challenge)
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Bootstrap(ctx, SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		CeremonyID:     opts.CeremonyID,
		DisplayName:    "Owner",
		Attestation:    att,
	})
	if err != nil {
		t.Fatal(err)
	}

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	x := make([]byte, 32)
	y := make([]byte, 32)
	cases := []struct {
		name string
		raw  []byte
	}{
		{"eddsa", mustCOSE(t, coseOKP{Kty: 1, Alg: -8, Crv: 6, X: pub})},
		{"alg 0", mustCOSE(t, coseEC2{Kty: 2, Alg: 0, Crv: 1, X: x, Y: y})},
		{"off curve", mustCOSE(t, coseEC2{Kty: 2, Alg: -7, Crv: 1, X: make([]byte, 32), Y: make([]byte, 32)})},
		{"text", mustCOSE(t, "not-a-cose-key")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg, err := svc.BeginRegistration(ctx, res.OwnerID)
			if err != nil {
				t.Fatal(err)
			}
			soft := NewTestAuthenticator(t, "localhost", "http://localhost:5173")
			bad, err := soft.CreateAttestationWithCOSE(reg.Challenge, tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			_, err = svc.FinishRegistration(ctx, res.OwnerID, FinishRegistrationRequest{
				CeremonyID:  reg.CeremonyID,
				Attestation: bad,
			})
			if err == nil {
				t.Fatalf("%s attestation was stored", tc.name)
			}
			creds, err := svc.Store.ListCredentials(ctx, res.OwnerID)
			if err != nil {
				t.Fatal(err)
			}
			if len(creds) != 1 {
				t.Fatalf("%s stored %d credentials", tc.name, len(creds))
			}
		})
	}
}

type coseEC2 struct {
	Kty int64  `cbor:"1,keyasint"`
	Alg int64  `cbor:"3,keyasint"`
	Crv int64  `cbor:"-1,keyasint"`
	X   []byte `cbor:"-2,keyasint"`
	Y   []byte `cbor:"-3,keyasint"`
}

type coseOKP struct {
	Kty int64  `cbor:"1,keyasint"`
	Alg int64  `cbor:"3,keyasint"`
	Crv int64  `cbor:"-1,keyasint"`
	X   []byte `cbor:"-2,keyasint"`
}

func mustCOSE(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := webauthncbor.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

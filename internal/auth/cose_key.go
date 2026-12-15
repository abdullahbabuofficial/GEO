package auth

import (
	"crypto/elliptic"
	"math/big"

	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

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
		if k.Algorithm != int64(webauthncose.AlgES256) || k.Curve != 1 || len(k.XCoord) != 32 || len(k.YCoord) != 32 {
			return ErrUnauthorized
		}
		x := new(big.Int).SetBytes(k.XCoord)
		y := new(big.Int).SetBytes(k.YCoord)
		if !elliptic.P256().IsOnCurve(x, y) {
			return ErrUnauthorized
		}
	case webauthncose.RSAPublicKeyData:
		if k.Algorithm != int64(webauthncose.AlgRS256) || len(k.Modulus) < 256 || len(k.Exponent) == 0 {
			return ErrUnauthorized
		}
	default:
		return ErrUnauthorized
	}
	return nil
}

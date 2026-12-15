package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"

	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptCost        = bcrypt.DefaultCost
	sessionTokenBytes = 32
	challengeBytes    = 32
	recoveryCodeBytes = 10
)

// RandomBytes returns n cryptographically random bytes.
func RandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return nil, err
	}
	return b, nil
}

// HashToken returns SHA-256 of a session/enrollment token.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// HashTokenBytes returns SHA-256 of raw bytes.
func HashTokenBytes(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

// NewSessionToken creates a URL-safe session secret and its hash.
func NewSessionToken() (plaintext string, hash []byte, err error) {
	b, err := RandomBytes(sessionTokenBytes)
	if err != nil {
		return "", nil, err
	}
	plaintext = base64.RawURLEncoding.EncodeToString(b)
	return plaintext, HashToken(plaintext), nil
}

// NewChallenge returns a WebAuthn-style challenge (raw + base64url).
func NewChallenge() (raw []byte, b64 string, err error) {
	raw, err = RandomBytes(challengeBytes)
	if err != nil {
		return nil, "", err
	}
	return raw, base64.RawURLEncoding.EncodeToString(raw), nil
}

// HashRecoveryCode bcrypt-hashes a recovery code.
func HashRecoveryCode(code string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(code), bcryptCost)
}

// GenerateRecoveryCodes returns n plaintext codes and their hashed records (hashes only for storage).
func GenerateRecoveryCodes(n int) (plain []string, hashes [][]byte, err error) {
	plain = make([]string, 0, n)
	hashes = make([][]byte, 0, n)
	for i := 0; i < n; i++ {
		b, err := RandomBytes(recoveryCodeBytes)
		if err != nil {
			return nil, nil, err
		}
		code := hex.EncodeToString(b)
		h, err := HashRecoveryCode(code)
		if err != nil {
			return nil, nil, err
		}
		plain = append(plain, code)
		hashes = append(hashes, h)
	}
	return plain, hashes, nil
}

// EncodeB64 encodes bytes as base64url without padding.
func EncodeB64(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

// DecodeB64 decodes base64url (raw or std).
func DecodeB64(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	b, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("invalid base64: %w", err)
	}
	return b, nil
}

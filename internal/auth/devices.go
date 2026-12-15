package auth

import (
	"context"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

// EnrollStartRequest begins device enrollment.
type EnrollStartRequest struct {
	Label    string `json:"label"`
	Platform string `json:"platform"`
}

// EnrollStartResult returns QR/payload material with an expiring token.
type EnrollStartResult struct {
	DeviceID        string    `json:"device_id"`
	EnrollmentToken string    `json:"enrollment_token"`
	ExpiresAt       time.Time `json:"expires_at"`
	QRPayload       string    `json:"qr_payload"`
}

// EnrollConfirmRequest confirms enrollment from the device being enrolled.
type EnrollConfirmRequest struct {
	EnrollmentToken string `json:"enrollment_token"`
	DevicePublicKey string `json:"device_public_key"`
	DeviceLabel     string `json:"device_label,omitempty"`
	Platform        string `json:"platform,omitempty"`
}

// EnrollConfirmResult is returned once with the plaintext device credential and HMAC ingest secret.
type EnrollConfirmResult struct {
	DeviceID     string `json:"device_id"`
	DeviceToken  string `json:"device_token"`
	IngestSecret string `json:"ingest_secret"`
	Device       Device `json:"-"`
}

const enrollTTL = 15 * time.Minute

// StartEnrollment creates a pending device with an expiring enrollment token.
func (s *Service) StartEnrollment(ctx context.Context, ownerID string, req EnrollStartRequest) (*EnrollStartResult, error) {
	if req.Label == "" {
		req.Label = "Device"
	}
	if req.Platform == "" {
		req.Platform = "android"
	}
	token, err := RandomBytes(24)
	if err != nil {
		return nil, err
	}
	plain := base64.RawURLEncoding.EncodeToString(token)
	hash := HashToken(plain)
	now := time.Now().UTC()
	exp := now.Add(enrollTTL)
	id := uuid.NewString()
	d := Device{
		ID:                   id,
		OwnerID:              ownerID,
		Label:                req.Label,
		Platform:             req.Platform,
		Status:               DevicePending,
		EnrollmentSecretHash: hash,
		EnrollmentTokenExp:   &exp,
		CreatedAt:            now,
	}
	if err := s.Store.CreateDevice(ctx, d); err != nil {
		return nil, err
	}
	qr := "geo-enroll://" + plain
	return &EnrollStartResult{
		DeviceID:        id,
		EnrollmentToken: plain,
		ExpiresAt:       exp,
		QRPayload:       qr,
	}, nil
}

// ConfirmEnrollment binds a device public key (if provided), issues a one-time 32-byte
// device credential / HMAC ingest secret, and activates the device. The plaintext secret is returned only once.
func (s *Service) ConfirmEnrollment(ctx context.Context, req EnrollConfirmRequest) (*EnrollConfirmResult, error) {
	if req.EnrollmentToken == "" {
		return nil, ErrInvalidEnrollment
	}
	hash := HashToken(req.EnrollmentToken)
	d, err := s.Store.GetDeviceByEnrollmentTokenHash(ctx, hash)
	if err != nil {
		return nil, ErrInvalidEnrollment
	}
	if d.Status == DeviceRevoked {
		return nil, ErrDeviceRevoked
	}
	if d.EnrollmentTokenExp != nil && time.Now().UTC().After(*d.EnrollmentTokenExp) {
		return nil, ErrInvalidEnrollment
	}

	var pub []byte
	if req.DevicePublicKey != "" {
		decoded, err := DecodeB64(req.DevicePublicKey)
		if err != nil || len(decoded) == 0 {
			return nil, ErrInvalidEnrollment
		}
		pub = decoded
	}

	ingestSecret, err := RandomBytes(32)
	if err != nil {
		return nil, err
	}
	tokenPlain := EncodeB64(ingestSecret)
	tokenHash := HashToken(tokenPlain)

	if req.DeviceLabel != "" {
		d.Label = req.DeviceLabel
	}
	if req.Platform != "" {
		d.Platform = req.Platform
	}
	d.DevicePublicKey = pub
	d.DeviceTokenHash = tokenHash
	d.IngestSecret = ingestSecret
	d.Status = DeviceActive
	d.EnrollmentSecretHash = nil
	d.EnrollmentTokenExp = nil
	if err := s.Store.UpdateDevice(ctx, *d); err != nil {
		return nil, err
	}
	return &EnrollConfirmResult{
		DeviceID:     d.ID,
		DeviceToken:  tokenPlain,
		IngestSecret: tokenPlain,
		Device:       *d,
	}, nil
}

// ListDevices returns devices for an owner.
func (s *Service) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	return s.Store.ListDevices(ctx, ownerID)
}

// GetDevice returns a device if owned by ownerID.
func (s *Service) GetDevice(ctx context.Context, ownerID, deviceID string) (*Device, error) {
	d, err := s.Store.GetDevice(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	if d.OwnerID != ownerID {
		return nil, ErrNotFound
	}
	return d, nil
}

// RevokeDevice marks a device revoked and wipes its enrollment and ingest secrets.
func (s *Service) RevokeDevice(ctx context.Context, ownerID, deviceID string) (*Device, error) {
	d, err := s.GetDevice(ctx, ownerID, deviceID)
	if err != nil {
		return nil, err
	}
	if d.Status == DeviceRevoked {
		return d, nil
	}
	now := time.Now().UTC()
	d.Status = DeviceRevoked
	d.RevokedAt = &now
	d.EnrollmentSecretHash = nil
	d.EnrollmentTokenExp = nil
	d.IngestSecret = nil
	d.DeviceTokenHash = nil
	if err := s.Store.UpdateDevice(ctx, *d); err != nil {
		return nil, err
	}
	return d, nil
}

package auth_test

import (
	"context"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestRevokeDevice(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)
	authenticator := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, authenticator)

	enroll, err := svc.StartEnrollment(ctx, boot.OwnerID, auth.EnrollStartRequest{
		Label:    "Phone",
		Platform: "android",
	})
	require.NoError(t, err)
	require.NotEmpty(t, enroll.EnrollmentToken)
	require.NotEmpty(t, enroll.QRPayload)

	res, err := svc.ConfirmEnrollment(ctx, auth.EnrollConfirmRequest{
		EnrollmentToken: enroll.EnrollmentToken,
		DevicePublicKey: auth.EncodeB64([]byte("device-pub")),
	})
	require.NoError(t, err)
	require.Equal(t, auth.DeviceActive, res.Device.Status)
	require.Equal(t, []byte("device-pub"), res.Device.DevicePublicKey)
	require.Equal(t, enroll.DeviceID, res.DeviceID)
	require.NotEmpty(t, res.DeviceToken)
	require.Equal(t, res.DeviceToken, res.IngestSecret)
	require.Len(t, res.Device.IngestSecret, 32)
	require.Equal(t, auth.HashToken(res.DeviceToken), res.Device.DeviceTokenHash)

	revoked, err := svc.RevokeDevice(ctx, boot.OwnerID, enroll.DeviceID)
	require.NoError(t, err)
	require.Equal(t, auth.DeviceRevoked, revoked.Status)
	require.NotNil(t, revoked.RevokedAt)
	require.Empty(t, revoked.IngestSecret)
	require.Empty(t, revoked.DeviceTokenHash)

	got, err := svc.GetDevice(ctx, boot.OwnerID, enroll.DeviceID)
	require.NoError(t, err)
	require.Equal(t, auth.DeviceRevoked, got.Status)
	require.Empty(t, got.IngestSecret)
}

func TestConfirmEnrollmentDoesNotInventPublicKey(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)
	authenticator := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, authenticator)

	// Invalid base64 device_public_key must be rejected.
	enroll1, err := svc.StartEnrollment(ctx, boot.OwnerID, auth.EnrollStartRequest{
		Label:    "Phone1",
		Platform: "android",
	})
	require.NoError(t, err)
	_, err = svc.ConfirmEnrollment(ctx, auth.EnrollConfirmRequest{
		EnrollmentToken: enroll1.EnrollmentToken,
		DevicePublicKey: "!!!not-valid-base64!!!",
	})
	require.ErrorIs(t, err, auth.ErrInvalidEnrollment)

	// Empty device_public_key must stay empty (not invented randomly), while IngestSecret is still issued.
	res, err := svc.ConfirmEnrollment(ctx, auth.EnrollConfirmRequest{
		EnrollmentToken: enroll1.EnrollmentToken,
		DevicePublicKey: "",
	})
	require.NoError(t, err)
	require.Empty(t, res.Device.DevicePublicKey)
	require.Len(t, res.Device.IngestSecret, 32)
	require.NotEmpty(t, res.DeviceToken)
}

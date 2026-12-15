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
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "tok",
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
	}
	boot, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "tok",
		DisplayName:    "Owner",
	})
	require.NoError(t, err)

	enroll, err := svc.StartEnrollment(ctx, boot.OwnerID, auth.EnrollStartRequest{
		Label:    "Phone",
		Platform: "android",
	})
	require.NoError(t, err)
	require.NotEmpty(t, enroll.EnrollmentToken)
	require.NotEmpty(t, enroll.QRPayload)

	dev, err := svc.ConfirmEnrollment(ctx, auth.EnrollConfirmRequest{
		EnrollmentToken: enroll.EnrollmentToken,
		DevicePublicKey: auth.EncodeB64([]byte("device-pub")),
	})
	require.NoError(t, err)
	require.Equal(t, auth.DeviceActive, dev.Status)
	require.NotEmpty(t, dev.DevicePublicKey)

	revoked, err := svc.RevokeDevice(ctx, boot.OwnerID, enroll.DeviceID)
	require.NoError(t, err)
	require.Equal(t, auth.DeviceRevoked, revoked.Status)
	require.NotNil(t, revoked.RevokedAt)

	got, err := svc.GetDevice(ctx, boot.OwnerID, enroll.DeviceID)
	require.NoError(t, err)
	require.Equal(t, auth.DeviceRevoked, got.Status)
}

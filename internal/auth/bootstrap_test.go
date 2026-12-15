package auth_test

import (
	"context"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestBootstrapOnceOnly(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "test-bootstrap-token-abcdef",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost:5173"},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}

	status, err := svc.Status(ctx)
	require.NoError(t, err)
	require.True(t, status.SetupRequired)
	require.False(t, status.SetupCompleted)

	res, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "test-bootstrap-token-abcdef",
		DisplayName:    "Owner",
	})
	require.NoError(t, err)
	require.NotEmpty(t, res.SessionToken)
	require.NotEmpty(t, res.OwnerID)
	require.Len(t, res.RecoveryCodes, 10)

	status, err = svc.Status(ctx)
	require.NoError(t, err)
	require.False(t, status.SetupRequired)
	require.True(t, status.SetupCompleted)

	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "test-bootstrap-token-abcdef",
		DisplayName:    "Other",
	})
	require.ErrorIs(t, err, auth.ErrAlreadySetup)

	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "wrong-token",
		DisplayName:    "X",
	})
	require.ErrorIs(t, err, auth.ErrAlreadySetup)
}

func TestBootstrapRejectsBadToken(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "expected",
		SessionTTL:     auth.DefaultSessionTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
	}
	_, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "nope",
		DisplayName:    "Owner",
	})
	require.ErrorIs(t, err, auth.ErrInvalidBootstrap)
}

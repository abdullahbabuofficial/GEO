package auth_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func newTestService(t *testing.T, store auth.Store) *auth.Service {
	t.Helper()
	return &auth.Service{
		Store:          store,
		BootstrapToken: "test-bootstrap-token-abcdef",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost:5173"},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
}

func bootstrapWithAuthenticator(t *testing.T, svc *auth.Service, a *auth.SoftwareAuthenticator) *auth.SetupResult {
	t.Helper()
	ctx := context.Background()
	opts, err := svc.BeginBootstrap(ctx, svc.BootstrapToken, "Owner")
	require.NoError(t, err)
	require.NotEmpty(t, opts.CeremonyID)
	require.NotEmpty(t, opts.Challenge)

	att, err := a.CreateAttestation(opts.Challenge)
	require.NoError(t, err)

	res, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		CeremonyID:     opts.CeremonyID,
		DisplayName:    "Owner",
		Attestation:    att,
		FriendlyName:   "Test Key",
	})
	require.NoError(t, err)
	return res
}

func TestBootstrapOnceOnly(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)
	authenticator := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")

	status, err := svc.Status(ctx)
	require.NoError(t, err)
	require.True(t, status.SetupRequired)
	require.False(t, status.SetupCompleted)

	res := bootstrapWithAuthenticator(t, svc, authenticator)
	require.NotEmpty(t, res.SessionToken)
	require.NotEmpty(t, res.OwnerID)
	require.Len(t, res.RecoveryCodes, 10)

	status, err = svc.Status(ctx)
	require.NoError(t, err)
	require.False(t, status.SetupRequired)
	require.True(t, status.SetupCompleted)

	_, err = svc.BeginBootstrap(ctx, svc.BootstrapToken, "Other")
	require.ErrorIs(t, err, auth.ErrAlreadySetup)

	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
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
	svc := newTestService(t, store)
	svc.BootstrapToken = "expected"

	_, err := svc.BeginBootstrap(ctx, "nope", "Owner")
	require.ErrorIs(t, err, auth.ErrInvalidBootstrap)

	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: "nope",
		DisplayName:    "Owner",
	})
	require.ErrorIs(t, err, auth.ErrInvalidBootstrap)
}

func TestBootstrapRejectsMissingOrForgedAttestation(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)

	// Missing attestation & ceremonyId.
	_, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Fake/scaffold attestation payload.
	opts, err := svc.BeginBootstrap(ctx, svc.BootstrapToken, "Owner")
	require.NoError(t, err)
	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		CeremonyID:     opts.CeremonyID,
		DisplayName:    "Owner",
		Attestation:    json.RawMessage(`{"publicKey":"client-invented-key"}`),
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Reusing the consumed ceremony fails.
	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		CeremonyID:     opts.CeremonyID,
		DisplayName:    "Owner",
		Attestation:    json.RawMessage(`{}`),
	})
	require.ErrorIs(t, err, auth.ErrCeremonyExpired)

	// Wrong origin is rejected.
	opts2, err := svc.BeginBootstrap(ctx, svc.BootstrapToken, "Owner")
	require.NoError(t, err)
	wrongOriginAuth := auth.NewTestAuthenticator(t, "localhost", "https://evil.example.com")
	badAtt, err := wrongOriginAuth.CreateAttestation(opts2.Challenge)
	require.NoError(t, err)
	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		CeremonyID:     opts2.CeremonyID,
		DisplayName:    "Owner",
		Attestation:    badAtt,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Setup must remain incomplete after rejected attempts.
	st, err := svc.Status(ctx)
	require.NoError(t, err)
	require.True(t, st.SetupRequired)
	require.False(t, st.SetupCompleted)
}

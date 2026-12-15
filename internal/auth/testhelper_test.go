package auth_test

import (
	"context"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func ensureRP(svc *auth.Service) {
	if svc.RPID == "" {
		svc.RPID = "localhost"
	}
	if len(svc.RPOrigins) == 0 {
		svc.RPOrigins = []string{"http://localhost"}
	}
	if svc.CeremonyTTL == 0 {
		svc.CeremonyTTL = auth.DefaultCeremonyTTL()
	}
	if svc.SessionTTL == 0 {
		svc.SessionTTL = auth.DefaultSessionTTL()
	}
	if svc.StepUpTTL == 0 {
		svc.StepUpTTL = auth.DefaultStepUpTTL()
	}
}

// mustBootstrap completes setup with a software authenticator attestation.
func mustBootstrap(t *testing.T, svc *auth.Service, name string) (*auth.SetupResult, *auth.SoftwareAuthenticator) {
	t.Helper()
	ensureRP(svc)
	if name == "" {
		name = "Owner"
	}
	ctx := context.Background()
	opts, err := svc.BeginBootstrap(ctx, name)
	require.NoError(t, err)
	soft, err := auth.NewSoftwareAuthenticator()
	require.NoError(t, err)
	att, err := soft.Create(auth.SoftwareCeremony{
		RPID:      svc.RPID,
		Origin:    svc.RPOrigins[0],
		Challenge: opts.Challenge,
	})
	require.NoError(t, err)
	handle, err := auth.DecodeB64(opts.User.ID)
	require.NoError(t, err)
	soft.SetUserHandle(handle)
	res, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    name,
		CeremonyID:     opts.CeremonyID,
		Attestation:    att,
	})
	require.NoError(t, err)
	return res, soft
}

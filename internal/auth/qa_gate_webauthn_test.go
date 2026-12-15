package auth_test

import (
	"context"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestFinishLoginRejectsCrossOrigin(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)
	soft := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, soft)

	opts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	soft.CrossOrigin = true
	assertion, err := soft.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	before, err := store.ListSessions(ctx, boot.OwnerID)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  assertion,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	after, err := store.ListSessions(ctx, boot.OwnerID)
	require.NoError(t, err)
	require.Equal(t, len(before), len(after))
}

func TestFinishRegistrationRejectsCrossOrigin(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)
	primary := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, primary)

	opts, err := svc.BeginRegistration(ctx, boot.OwnerID)
	require.NoError(t, err)
	secondary := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	secondary.CrossOrigin = true
	att, err := secondary.CreateAttestation(opts.Challenge)
	require.NoError(t, err)
	_, err = svc.FinishRegistration(ctx, boot.OwnerID, auth.FinishRegistrationRequest{
		CeremonyID:  opts.CeremonyID,
		Attestation: att,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	creds, err := store.ListCredentials(ctx, boot.OwnerID)
	require.NoError(t, err)
	require.Len(t, creds, 1)
}

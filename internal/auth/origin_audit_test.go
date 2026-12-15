package auth

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResolveRPIDForContext(t *testing.T) {
	svc := &Service{
		RPID: "dikk.tail654799.ts.net",
		RPOrigins: []string{
			"https://dikk.tail654799.ts.net",
			"https://localhost:8443",
			"https://app.dikk.tail654799.ts.net",
		},
	}

	// No request origin preserves configured RPID for unit tests & CLI callers.
	rpID, err := svc.ResolveRPIDForContext(context.Background())
	require.NoError(t, err)
	require.Equal(t, "dikk.tail654799.ts.net", rpID)

	// Matching primary Tailscale origin keeps default RPID.
	rpID, err = svc.ResolveRPIDForContext(WithRequestOrigin(context.Background(), "https://dikk.tail654799.ts.net"))
	require.NoError(t, err)
	require.Equal(t, "dikk.tail654799.ts.net", rpID)

	// Subdomain of configured RPID keeps parent RPID for cross-subdomain passkeys.
	rpID, err = svc.ResolveRPIDForContext(WithRequestOrigin(context.Background(), "https://app.dikk.tail654799.ts.net"))
	require.NoError(t, err)
	require.Equal(t, "dikk.tail654799.ts.net", rpID)

	// Separate allowlisted local origin uses its own hostname as RPID.
	rpID, err = svc.ResolveRPIDForContext(WithRequestOrigin(context.Background(), "https://localhost:8443"))
	require.NoError(t, err)
	require.Equal(t, "localhost", rpID)

	// Disallowed origin fails closed.
	_, err = svc.ResolveRPIDForContext(WithRequestOrigin(context.Background(), "https://evil.example"))
	require.ErrorIs(t, err, ErrUnauthorized)
}

func TestMultiOriginBootstrapAndLogin(t *testing.T) {
	store := NewMemoryStore()
	svc := &Service{
		Store:          store,
		BootstrapToken: "multi-origin-bootstrap-1234",
		RPID:           "dikk.tail654799.ts.net",
		RPOrigins: []string{
			"https://dikk.tail654799.ts.net",
			"https://localhost:8443",
		},
		SessionTTL:  DefaultSessionTTL(),
		StepUpTTL:   DefaultStepUpTTL(),
		CeremonyTTL: DefaultCeremonyTTL(),
		CookieName:  "geo_session",
	}

	ctx := WithRequestOrigin(context.Background(), "https://localhost:8443")
	opts, err := svc.BeginBootstrap(ctx, "multi-origin-bootstrap-1234", "Owner")
	require.NoError(t, err)
	require.Equal(t, "localhost", opts.RP.ID)

	wa := NewTestAuthenticator(t, "localhost", "https://localhost:8443")
	att, err := wa.CreateAttestation(opts.Challenge)
	require.NoError(t, err)

	boot, err := svc.Bootstrap(ctx, SetupRequest{
		BootstrapToken: "multi-origin-bootstrap-1234",
		CeremonyID:     opts.CeremonyID,
		DisplayName:    "Owner",
		FriendlyName:   "Local Dev Key",
		Attestation:    att,
	})
	require.NoError(t, err)
	require.NotEmpty(t, boot.OwnerID)

	loginOpts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	require.Equal(t, "localhost", loginOpts.RPID)

	assertion, err := wa.CreateAssertion(loginOpts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)

	res, err := svc.FinishLogin(ctx, FinishLoginRequest{
		CeremonyID: loginOpts.CeremonyID,
		Assertion:  assertion,
	})
	require.NoError(t, err)
	require.NotEmpty(t, res.SessionID)
}

func TestMemoryStoreListAuditEventsPagePagination(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	const ownerID = "00000000-0000-4000-8000-000000000001"

	for i := 1; i <= 5; i++ {
		_, err := store.AppendAuditEvent(ctx, AuditEvent{
			OwnerID:      ownerID,
			Actor:        "owner",
			Action:       fmt.Sprintf("evt.%d", i),
			ResourceType: "session",
			ResourceID:   fmt.Sprintf("res-%d", i),
		})
		require.NoError(t, err)
	}

	page1, cursor1, valid1, err := store.ListAuditEventsPage(ctx, ownerID, 2, 0)
	require.NoError(t, err)
	require.True(t, valid1)
	require.Len(t, page1, 2)
	require.Equal(t, "evt.5", page1[0].Action)
	require.Equal(t, "evt.4", page1[1].Action)
	require.Equal(t, page1[1].ID, cursor1)

	page2, cursor2, valid2, err := store.ListAuditEventsPage(ctx, ownerID, 2, cursor1)
	require.NoError(t, err)
	require.True(t, valid2)
	require.Len(t, page2, 2)
	require.Equal(t, "evt.3", page2[0].Action)
	require.Equal(t, "evt.2", page2[1].Action)
	require.Equal(t, page2[1].ID, cursor2)

	page3, cursor3, valid3, err := store.ListAuditEventsPage(ctx, ownerID, 2, cursor2)
	require.NoError(t, err)
	require.True(t, valid3)
	require.Len(t, page3, 1)
	require.Equal(t, "evt.1", page3[0].Action)
	require.Zero(t, cursor3)
}

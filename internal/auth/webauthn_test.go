package auth_test

import (
	"context"
	"encoding/base64"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func newAuthService(t *testing.T) *auth.Service {
	t.Helper()
	return &auth.Service{
		Store:          auth.NewMemoryStore(),
		BootstrapToken: "test-bootstrap-token-abcdef",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost:5173"},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
}

func TestFinishLoginVerification(t *testing.T) {
	cases := []struct {
		name    string
		flaw    string
		wantErr error
	}{
		{name: "valid assertion issues one session", flaw: "valid"},
		{name: "forged signature", flaw: "signature", wantErr: auth.ErrUnauthorized},
		{name: "wrong origin", flaw: "origin", wantErr: auth.ErrUnauthorized},
		{name: "wrong rpId", flaw: "rpid", wantErr: auth.ErrUnauthorized},
		{name: "reused sign count", flaw: "signcount", wantErr: auth.ErrUnauthorized},
		{name: "expired ceremony", flaw: "expired", wantErr: auth.ErrCeremonyExpired},
		{name: "replayed ceremony", flaw: "replay", wantErr: auth.ErrCeremonyExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc := newAuthService(t)
			_, soft := mustBootstrap(t, svc, "Owner")
			before, err := svc.Store.ListSessions(ctx, "")
			require.NoError(t, err)
			// ListSessions filters by owner id; count via a login-less read of the owner.
			owner, err := svc.Store.GetOwner(ctx)
			require.NoError(t, err)
			before, err = svc.Store.ListSessions(ctx, owner.ID)
			require.NoError(t, err)

			if tc.flaw == "signcount" {
				req := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
					RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1,
				}, false)
				_, err = svc.FinishLogin(ctx, req)
				require.NoError(t, err)
				replay := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
					RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1,
				}, false)
				_, err = svc.FinishLogin(ctx, replay)
				require.ErrorIs(t, err, auth.ErrUnauthorized)
				stored, err := svc.Store.GetCredentialByCredentialID(ctx, soft.CredentialID())
				require.NoError(t, err)
				require.Equal(t, uint32(1), stored.SignCount)
				return
			}

			ttl := svc.CeremonyTTL
			if tc.flaw == "expired" {
				svc.CeremonyTTL = -time.Minute
			}
			spec := auth.SoftwareCeremony{RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1}
			switch tc.flaw {
			case "origin":
				spec.Origin = "https://evil.example"
			case "rpid":
				spec.RPID = "evil.example"
			}
			req := assertionRequest(t, svc, soft, spec, false)
			svc.CeremonyTTL = ttl
			if tc.flaw == "signature" {
				raw, err := base64.RawURLEncoding.DecodeString(req.Assertion.Signature)
				require.NoError(t, err)
				require.NotEmpty(t, raw)
				raw[len(raw)-1] ^= 0xff
				req.Assertion.Signature = base64.RawURLEncoding.EncodeToString(raw)
			}

			res, err := svc.FinishLogin(ctx, req)
			if tc.wantErr != nil && tc.flaw != "replay" {
				require.ErrorIs(t, err, tc.wantErr)
				after, listErr := svc.Store.ListSessions(ctx, owner.ID)
				require.NoError(t, listErr)
				require.Len(t, after, len(before))
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, res.SessionToken)
			require.False(t, res.StepUp)
			after, err := svc.Store.ListSessions(ctx, owner.ID)
			require.NoError(t, err)
			require.Len(t, after, len(before)+1)

			_, err = svc.FinishLogin(ctx, req)
			require.ErrorIs(t, err, auth.ErrCeremonyExpired)
			again, err := svc.Store.ListSessions(ctx, owner.ID)
			require.NoError(t, err)
			require.Len(t, again, len(after))
			if tc.flaw == "replay" {
				return
			}
			stored, err := svc.Store.GetCredentialByCredentialID(ctx, soft.CredentialID())
			require.NoError(t, err)
			require.Equal(t, uint32(1), stored.SignCount)
			require.NotNil(t, stored.LastUsedAt)
		})
	}
}

func assertionRequest(t *testing.T, svc *auth.Service, soft *auth.SoftwareAuthenticator, spec auth.SoftwareCeremony, stepUp bool) auth.FinishLoginRequest {
	t.Helper()
	ctx := context.Background()
	opts, err := svc.BeginLogin(ctx, stepUp)
	require.NoError(t, err)
	spec.Challenge = opts.Challenge
	assertion, err := soft.Assert(spec)
	require.NoError(t, err)
	return auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  &assertion,
	}
}

func TestPackedSelfSignature(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	opts, err := svc.BeginBootstrap(ctx, "Owner")
	require.NoError(t, err)
	soft, err := auth.NewSoftwareAuthenticator()
	require.NoError(t, err)
	bad, err := soft.CreatePacked(auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], Challenge: opts.Challenge,
	}, false)
	require.NoError(t, err)
	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
		CeremonyID:     opts.CeremonyID,
		Attestation:    bad,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	st, err := svc.Status(ctx)
	require.NoError(t, err)
	require.False(t, st.SetupCompleted)

	opts, err = svc.BeginBootstrap(ctx, "Owner")
	require.NoError(t, err)
	good, err := soft.CreatePacked(auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], Challenge: opts.Challenge,
	}, true)
	require.NoError(t, err)
	res, err := svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
		CeremonyID:     opts.CeremonyID,
		Attestation:    good,
	})
	require.NoError(t, err)
	require.NotEmpty(t, res.SessionToken)
}

func TestFinishLoginRejectsCrossOrigin(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	_, soft := mustBootstrap(t, svc, "Owner")
	req := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1, CrossOrigin: true,
	}, false)
	_, err := svc.FinishLogin(ctx, req)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
}

func TestFinishLoginRejectsCeremonyIDAndScaffold(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	_, _ = mustBootstrap(t, svc, "Owner")
	owner, err := svc.Store.GetOwner(ctx)
	require.NoError(t, err)
	before, err := svc.Store.ListSessions(ctx, owner.ID)
	require.NoError(t, err)

	opts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{CeremonyID: opts.CeremonyID})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	opts, err = svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID:   opts.CeremonyID,
		CredentialID: "scaffold",
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	after, err := svc.Store.ListSessions(ctx, owner.ID)
	require.NoError(t, err)
	require.Len(t, after, len(before))
}

func TestStepUpRequiresAssertionAndCookieSession(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	boot, soft := mustBootstrap(t, svc, "Owner")
	owner, err := svc.Store.GetOwner(ctx)
	require.NoError(t, err)

	opts, err := svc.BeginLogin(ctx, true)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{CeremonyID: opts.CeremonyID, SessionFromCookie: true, SessionID: boot.SessionID})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	sess, err := svc.Store.GetSessionByID(ctx, boot.SessionID)
	require.NoError(t, err)
	require.False(t, auth.HasStepUp(sess))

	req := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1,
	}, true)
	_, err = svc.FinishLogin(ctx, req)
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	sess, err = svc.Store.GetSessionByID(ctx, boot.SessionID)
	require.NoError(t, err)
	require.False(t, auth.HasStepUp(sess))

	otherID := uuid.NewString()
	require.NoError(t, svc.Store.CreateSession(ctx, auth.Session{
		ID:        otherID,
		OwnerID:   "other-owner",
		TokenHash: []byte("other"),
		CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}))
	mismatch := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1,
	}, true)
	mismatch.SessionID = otherID
	mismatch.SessionFromCookie = true
	_, err = svc.FinishLogin(ctx, mismatch)
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	okReq := assertionRequest(t, svc, soft, auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 2,
	}, true)
	okReq.SessionID = boot.SessionID
	okReq.SessionFromCookie = true
	res, err := svc.FinishLogin(ctx, okReq)
	require.NoError(t, err)
	require.True(t, res.StepUp)
	require.Empty(t, res.SessionToken)
	sess, err = svc.Store.GetSessionByID(ctx, boot.SessionID)
	require.NoError(t, err)
	require.True(t, auth.HasStepUp(sess))
	require.Equal(t, owner.ID, sess.OwnerID)
}

func TestFinishRegistrationRejectsRawPublicKey(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	boot, _ := mustBootstrap(t, svc, "Owner")
	before, err := svc.Store.ListCredentials(ctx, boot.OwnerID)
	require.NoError(t, err)

	opts, err := svc.BeginRegistration(ctx, boot.OwnerID)
	require.NoError(t, err)
	_, err = svc.FinishRegistration(ctx, boot.OwnerID, auth.FinishRegistrationRequest{
		CeremonyID:   opts.CeremonyID,
		CredentialID: "scaffold",
		PublicKey:    auth.EncodeB64([]byte("not-a-cose-key")),
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	after, err := svc.Store.ListCredentials(ctx, boot.OwnerID)
	require.NoError(t, err)
	require.Len(t, after, len(before))

	opts, err = svc.BeginRegistration(ctx, boot.OwnerID)
	require.NoError(t, err)
	extra, err := auth.NewSoftwareAuthenticator()
	require.NoError(t, err)
	att, err := extra.Create(auth.SoftwareCeremony{
		RPID:      svc.RPID,
		Origin:    svc.RPOrigins[0],
		Challenge: opts.Challenge,
	})
	require.NoError(t, err)
	cred, err := svc.FinishRegistration(ctx, boot.OwnerID, auth.FinishRegistrationRequest{
		CeremonyID:         opts.CeremonyID,
		FriendlyName:       "Laptop",
		CreationCredential: att,
		PublicKey:          auth.EncodeB64([]byte("ignored")),
	})
	require.NoError(t, err)
	require.Equal(t, "Laptop", cred.FriendlyName)
	require.NotEmpty(t, cred.PublicKey)

	extra.SetUserHandle(mustUserHandle(t, opts.User.ID))
	login := assertionRequest(t, svc, extra, auth.SoftwareCeremony{
		RPID: svc.RPID, Origin: svc.RPOrigins[0], SignCount: 1,
	}, false)
	res, err := svc.FinishLogin(ctx, login)
	require.NoError(t, err)
	require.NotEmpty(t, res.SessionToken)
}

func TestBootstrapRejectsFakePublicKey(t *testing.T) {
	ctx := context.Background()
	svc := newAuthService(t)
	opts, err := svc.BeginBootstrap(ctx, "Owner")
	require.NoError(t, err)
	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
		CeremonyID:     opts.CeremonyID,
		CredentialID:   auth.EncodeB64([]byte("fake-credential")),
		PublicKey:      auth.EncodeB64([]byte("not-a-cose-key")),
		Attestation: auth.CreationCredential{
			ID:                auth.EncodeB64([]byte("fake-credential")),
			RawID:             auth.EncodeB64([]byte("fake-credential")),
			Type:              "public-key",
			ClientDataJSON:    auth.EncodeB64([]byte(`{"type":"webauthn.create"}`)),
			AttestationObject: auth.EncodeB64([]byte("not-an-attestation-object")),
		},
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	status, err := svc.Status(ctx)
	require.NoError(t, err)
	require.True(t, status.SetupRequired)
	_, err = svc.Store.GetOwner(ctx)
	require.ErrorIs(t, err, auth.ErrNotFound)

	_, err = svc.Bootstrap(ctx, auth.SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
		PublicKey:      auth.EncodeB64([]byte("scaffold-public-key")),
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	status, err = svc.Status(ctx)
	require.NoError(t, err)
	require.False(t, status.SetupCompleted)
}

func mustUserHandle(t *testing.T, b64 string) []byte {
	t.Helper()
	b, err := auth.DecodeB64(b64)
	require.NoError(t, err)
	return b
}

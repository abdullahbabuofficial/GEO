package auth_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWebAuthnRegistrationLoginStepUpAndSignCount(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)

	primary := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, primary)

	// 1. Register a second passkey cryptographically.
	regOpts, err := svc.BeginRegistration(ctx, boot.OwnerID)
	require.NoError(t, err)
	require.NotEmpty(t, regOpts.CeremonyID)
	require.NotEmpty(t, regOpts.Challenge)
	require.Len(t, regOpts.ExcludeCredentials, 1)

	secondary := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	secAtt, err := secondary.CreateAttestation(regOpts.Challenge)
	require.NoError(t, err)

	secCred, err := svc.FinishRegistration(ctx, boot.OwnerID, auth.FinishRegistrationRequest{
		CeremonyID:   regOpts.CeremonyID,
		Attestation:  secAtt,
		FriendlyName: "YubiKey Backup",
	})
	require.NoError(t, err)
	require.Equal(t, "YubiKey Backup", secCred.FriendlyName)
	require.Equal(t, secondary.CredentialID, secCred.CredentialID)
	require.NotEmpty(t, secCred.PublicKey)

	// Reusing the registration ceremony fails.
	_, err = svc.FinishRegistration(ctx, boot.OwnerID, auth.FinishRegistrationRequest{
		CeremonyID:  regOpts.CeremonyID,
		Attestation: secAtt,
	})
	require.ErrorIs(t, err, auth.ErrCeremonyExpired)

	// 2. Cryptographic login with monotonic SignCount tracking.
	loginOpts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	require.Len(t, loginOpts.AllowCredentials, 2)

	assertion1, err := primary.CreateAssertion(loginOpts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	require.Equal(t, uint32(1), primary.SignCount)

	loginRes, err := svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: loginOpts.CeremonyID,
		Assertion:  assertion1,
	})
	require.NoError(t, err)
	require.NotEmpty(t, loginRes.SessionToken)
	require.NotEmpty(t, loginRes.SessionID)
	require.False(t, loginRes.StepUp)

	// Verify stored SignCount and LastUsedAt were updated.
	storedCred, err := store.GetCredentialByCredentialID(ctx, primary.CredentialID)
	require.NoError(t, err)
	require.Equal(t, uint32(1), storedCred.SignCount)
	require.NotNil(t, storedCred.LastUsedAt)

	// 3. Replayed / cloned SignCount (<= stored SignCount when stored > 0) MUST be rejected.
	cloneOpts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	replayedCountAssertion, err := primary.CreateAssertionWithSignCount(cloneOpts.Challenge, []byte(boot.OwnerID), 1)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: cloneOpts.CeremonyID,
		Assertion:  replayedCountAssertion,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Strictly greater SignCount succeeds.
	loginOpts2, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	assertion2, err := primary.CreateAssertionWithSignCount(loginOpts2.Challenge, []byte(boot.OwnerID), 2)
	require.NoError(t, err)
	primary.SignCount = 2
	loginRes2, err := svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: loginOpts2.CeremonyID,
		Assertion:  assertion2,
	})
	require.NoError(t, err)
	require.NotEmpty(t, loginRes2.SessionToken)

	// 4. Admin step-up requires valid session AND cryptographic assertion.
	stepOpts, err := svc.BeginLogin(ctx, true)
	require.NoError(t, err)
	require.True(t, stepOpts.StepUp)

	// Step-up without assertion must fail and must NOT elevate session.
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: stepOpts.CeremonyID,
		SessionID:  loginRes.SessionID,
		Assertion:  json.RawMessage(`"scaffold"`),
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
	sessAfterFail, err := store.GetSessionByID(ctx, loginRes.SessionID)
	require.NoError(t, err)
	require.False(t, auth.HasStepUp(sessAfterFail))

	// Step-up with missing SessionID fails.
	stepOptsMissingSess, err := svc.BeginLogin(ctx, true)
	require.NoError(t, err)
	stepAssert, err := primary.CreateAssertion(stepOptsMissingSess.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: stepOptsMissingSess.CeremonyID,
		Assertion:  stepAssert,
	})
	require.ErrorIs(t, err, auth.ErrInvalidSession)

	// Step-up with valid session and genuine assertion succeeds.
	stepOptsOK, err := svc.BeginLogin(ctx, true)
	require.NoError(t, err)
	stepAssertOK, err := primary.CreateAssertion(stepOptsOK.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	stepRes, err := svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: stepOptsOK.CeremonyID,
		SessionID:  loginRes.SessionID,
		Assertion:  stepAssertOK,
	})
	require.NoError(t, err)
	require.True(t, stepRes.StepUp)
	require.Equal(t, loginRes.SessionID, stepRes.SessionID)

	sessElevated, err := store.GetSessionByID(ctx, loginRes.SessionID)
	require.NoError(t, err)
	require.True(t, auth.HasStepUp(sessElevated))
}

func TestWebAuthnRejectsForgedAndInvalidAssertions(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	svc := newTestService(t, store)

	primary := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	boot := bootstrapWithAuthenticator(t, svc, primary)

	// Missing assertion.
	opts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{CeremonyID: opts.CeremonyID})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Forged signature (different private key claiming primary's CredentialID).
	opts, err = svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	attacker := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")
	attacker.CredentialID = primary.CredentialID
	forged, err := attacker.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  forged,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Wrong origin.
	opts, err = svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	wrongOrigin := *primary
	wrongOrigin.Origin = "https://phishing.example.com"
	badOriginAssert, err := wrongOrigin.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  badOriginAssert,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Wrong RPID.
	opts, err = svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	wrongRP := *primary
	wrongRP.RPID = "evil.example.com"
	badRPAssert, err := wrongRP.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  badRPAssert,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// User presence = false must fail.
	opts, err = svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	noUP := *primary
	noUP.UserPresent = false
	noUPAssert, err := noUP.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		Assertion:  noUPAssert,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)

	// Wrong owner session on step-up must fail.
	otherOwnerID := uuid.NewString()
	otherSessID := uuid.NewString()
	_, tokHash, err := auth.NewSessionToken()
	require.NoError(t, err)
	require.NoError(t, store.CreateSession(ctx, auth.Session{
		ID:        otherSessID,
		OwnerID:   otherOwnerID,
		TokenHash: tokHash,
		CreatedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}))
	opts, err = svc.BeginLogin(ctx, true)
	require.NoError(t, err)
	validAssert, err := primary.CreateAssertion(opts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	_, err = svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: opts.CeremonyID,
		SessionID:  otherSessID,
		Assertion:  validAssert,
	})
	require.ErrorIs(t, err, auth.ErrUnauthorized)
}

func TestConsentsAndAuditChainMemoryStore(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	ownerID := uuid.NewString()

	// Consents default to false when not granted.
	granted, err := store.IsConsentGranted(ctx, ownerID, "live_tracking")
	require.NoError(t, err)
	require.False(t, granted)

	// Grant consent.
	require.NoError(t, store.UpsertConsent(ctx, auth.Consent{
		OwnerID: ownerID,
		Purpose: "live_tracking",
		Granted: true,
		Version: "1",
	}))
	granted, err = store.IsConsentGranted(ctx, ownerID, "live_tracking")
	require.NoError(t, err)
	require.True(t, granted)

	c, err := store.GetConsent(ctx, ownerID, "live_tracking")
	require.NoError(t, err)
	require.True(t, c.Granted)
	require.NotNil(t, c.GrantedAt)
	require.Nil(t, c.RevokedAt)

	// Revoke consent.
	require.NoError(t, store.RevokeConsent(ctx, ownerID, "live_tracking"))
	granted, err = store.IsConsentGranted(ctx, ownerID, "live_tracking")
	require.NoError(t, err)
	require.False(t, granted)

	list, err := store.ListConsents(ctx, ownerID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.False(t, list[0].Granted)

	// Audit hash chain.
	e1, err := store.AppendAuditEvent(ctx, auth.AuditEvent{
		OwnerID:      ownerID,
		Actor:        "owner",
		Action:       "bootstrap.completed",
		ResourceType: "owner",
		ResourceID:   ownerID,
		Metadata:     map[string]any{"method": "webauthn"},
	})
	require.NoError(t, err)
	require.Empty(t, e1.PrevHash)
	require.Len(t, e1.Hash, 32)

	e2, err := store.AppendAuditEvent(ctx, auth.AuditEvent{
		OwnerID:      ownerID,
		Actor:        "owner",
		Action:       "device.enrolled",
		ResourceType: "device",
		ResourceID:   uuid.NewString(),
		Metadata:     map[string]any{"platform": "android"},
	})
	require.NoError(t, err)
	require.Equal(t, e1.Hash, e2.PrevHash)
	require.Len(t, e2.Hash, 32)

	events, valid, err := store.ListAuditEvents(ctx, ownerID, 10)
	require.NoError(t, err)
	require.True(t, valid)
	require.Len(t, events, 2)
	// Newest-first ordering.
	require.Equal(t, e2.ID, events[0].ID)
	require.Equal(t, e1.ID, events[1].ID)
}

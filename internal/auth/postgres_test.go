package auth_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

func TestOpenStoreUnsetUsesMemoryStore(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	store, pool, err := auth.OpenStore(context.Background())
	require.NoError(t, err)
	require.Nil(t, pool)
	_, ok := store.(*auth.MemoryStore)
	require.True(t, ok, "expected *MemoryStore when DATABASE_URL is empty")
}

func TestOpenStoreFailsClosedOnInvalidOrUnreachableDatabaseURL(t *testing.T) {
	cases := []struct {
		name string
		dsn  string
	}{
		{
			name: "malformed_dsn",
			dsn:  "://not-a-valid-dsn",
		},
		{
			name: "unreachable_postgres",
			dsn:  "postgres://geo_app:wrong@127.0.0.1:1/geo_sentinel?sslmode=disable&connect_timeout=1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tc.dsn)
			store, pool, err := auth.OpenStore(context.Background())
			require.Error(t, err)
			require.ErrorIs(t, err, auth.ErrDBUnavailable)
			require.Nil(t, store, "OpenStore must never fall back to MemoryStore when DATABASE_URL is set")
			require.Nil(t, pool)
		})
	}
}

func resetTestOwners(t *testing.T) {
	t.Helper()
	admin := os.Getenv("GEO_TEST_ADMIN_URL")
	if admin == "" {
		t.Skip("GEO_TEST_ADMIN_URL is required to reset the single owner before Postgres auth tests")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, admin)
	require.NoError(t, err)
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, `TRUNCATE owners CASCADE`)
	require.NoError(t, err)
}

func TestPostgresStoreIntegration(t *testing.T) {
	dsn := os.Getenv("GEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("GEO_TEST_DATABASE_URL not set; skipping PostgresStore integration test")
	}
	resetTestOwners(t)
	t.Setenv("DATABASE_URL", dsn)

	ctx := context.Background()
	store, pool, err := auth.OpenStore(ctx)
	require.NoError(t, err)
	require.NotNil(t, pool)
	defer pool.Close()

	_, ok := store.(*auth.PostgresStore)
	require.True(t, ok)

	svc := newTestService(t, store)
	authenticator := auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173")

	boot := bootstrapWithAuthenticator(t, svc, authenticator)
	require.NotEmpty(t, boot.OwnerID)
	require.NotEmpty(t, boot.SessionToken)

	// Login + SignCount update.
	loginOpts, err := svc.BeginLogin(ctx, false)
	require.NoError(t, err)
	assertion, err := authenticator.CreateAssertion(loginOpts.Challenge, []byte(boot.OwnerID))
	require.NoError(t, err)
	loginRes, err := svc.FinishLogin(ctx, auth.FinishLoginRequest{
		CeremonyID: loginOpts.CeremonyID,
		Assertion:  assertion,
	})
	require.NoError(t, err)
	require.NotEmpty(t, loginRes.SessionToken)

	// Step-up set and clear.
	require.NoError(t, store.SetStepUp(ctx, loginRes.SessionID, time.Now().UTC().Add(5*time.Minute)))
	elevated, err := store.GetSessionByID(ctx, loginRes.SessionID)
	require.NoError(t, err)
	require.True(t, auth.HasStepUp(elevated))
	require.NoError(t, store.ClearStepUp(ctx, loginRes.SessionID))
	cleared, err := store.GetSessionByID(ctx, loginRes.SessionID)
	require.NoError(t, err)
	require.False(t, auth.HasStepUp(cleared))
	require.Nil(t, cleared.StepUpExpiresAt)

	// Device enrollment + revoke.
	enroll, err := svc.StartEnrollment(ctx, boot.OwnerID, auth.EnrollStartRequest{
		Label:    "PG Phone",
		Platform: "android",
	})
	require.NoError(t, err)
	conf, err := svc.ConfirmEnrollment(ctx, auth.EnrollConfirmRequest{
		EnrollmentToken: enroll.EnrollmentToken,
		DevicePublicKey: auth.EncodeB64([]byte("pg-device-key")),
	})
	require.NoError(t, err)
	require.Len(t, conf.Device.IngestSecret, 32)
	_, err = svc.RevokeDevice(ctx, boot.OwnerID, conf.DeviceID)
	require.NoError(t, err)

	// Consents.
	granted, err := store.IsConsentGranted(ctx, boot.OwnerID, "live_tracking")
	require.NoError(t, err)
	require.False(t, granted)

	require.NoError(t, store.UpsertConsent(ctx, auth.Consent{
		OwnerID: boot.OwnerID,
		Purpose: "live_tracking",
		Granted: true,
		Version: "1",
	}))
	granted, err = store.IsConsentGranted(ctx, boot.OwnerID, "live_tracking")
	require.NoError(t, err)
	require.True(t, granted)

	require.NoError(t, store.RevokeConsent(ctx, boot.OwnerID, "live_tracking"))
	granted, err = store.IsConsentGranted(ctx, boot.OwnerID, "live_tracking")
	require.NoError(t, err)
	require.False(t, granted)

	// Audit chain.
	e1, err := store.AppendAuditEvent(ctx, auth.AuditEvent{
		OwnerID:      boot.OwnerID,
		Actor:        "owner",
		Action:       "test.event1",
		ResourceType: "owner",
		ResourceID:   boot.OwnerID,
		Metadata:     map[string]any{"k": "v1"},
	})
	require.NoError(t, err)
	e2, err := store.AppendAuditEvent(ctx, auth.AuditEvent{
		OwnerID:      boot.OwnerID,
		Actor:        "owner",
		Action:       "test.event2",
		ResourceType: "device",
		ResourceID:   uuid.NewString(),
		Metadata:     map[string]any{"k": "v2"},
	})
	require.NoError(t, err)
	require.Equal(t, e1.Hash, e2.PrevHash)

	events, valid, err := store.ListAuditEvents(ctx, boot.OwnerID, 10)
	require.NoError(t, err)
	require.True(t, valid)
	require.GreaterOrEqual(t, len(events), 2)
}

func TestStepUpClearMemoryStore(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()

	// Missing session returns ErrNotFound.
	require.ErrorIs(t, store.ClearStepUp(ctx, uuid.NewString()), auth.ErrNotFound)

	now := time.Now().UTC()
	sessID := uuid.NewString()
	require.NoError(t, store.CreateSession(ctx, auth.Session{
		ID:        sessID,
		OwnerID:   uuid.NewString(),
		TokenHash: []byte("hash-clear-step-up"),
		CreatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}))

	require.NoError(t, store.SetStepUp(ctx, sessID, now.Add(5*time.Minute)))
	elevated, err := store.GetSessionByID(ctx, sessID)
	require.NoError(t, err)
	require.True(t, auth.HasStepUp(elevated))

	require.NoError(t, store.ClearStepUp(ctx, sessID))
	cleared, err := store.GetSessionByID(ctx, sessID)
	require.NoError(t, err)
	require.False(t, auth.HasStepUp(cleared))
	require.Nil(t, cleared.StepUpExpiresAt)
	require.Nil(t, cleared.RevokedAt)
}

func TestDuplicateCredentialDoesNotOverwritePostgres(t *testing.T) {
	dsn := os.Getenv("GEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("GEO_TEST_DATABASE_URL not set")
	}
	resetTestOwners(t)
	t.Setenv("DATABASE_URL", dsn)
	ctx := context.Background()
	store, pool, err := auth.OpenStore(ctx)
	require.NoError(t, err)
	require.NotNil(t, pool)
	defer pool.Close()

	svc := newTestService(t, store)
	boot := bootstrapWithAuthenticator(t, svc, auth.NewTestAuthenticator(t, "localhost", "http://localhost:5173"))
	creds, err := store.ListCredentials(ctx, boot.OwnerID)
	require.NoError(t, err)
	require.NotEmpty(t, creds)
	original := creds[0]

	dup := original
	dup.ID = uuid.NewString()
	dup.PublicKey = []byte("attacker-public-key")
	dup.SignCount = 0
	err = store.SaveCredential(ctx, dup)
	require.ErrorIs(t, err, auth.ErrConflict)
	require.ErrorIs(t, err, pgx.ErrTxCommitRollback)

	got, err := store.GetCredentialByCredentialID(ctx, original.CredentialID)
	require.NoError(t, err)
	require.True(t, bytes.Equal(got.PublicKey, original.PublicKey), "public key was overwritten")
	require.Equal(t, original.SignCount, got.SignCount)
}

func TestResolveSessionClosedPoolIsUnavailable(t *testing.T) {
	dsn := os.Getenv("GEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("GEO_TEST_DATABASE_URL not set")
	}
	t.Setenv("DATABASE_URL", dsn)
	ctx := context.Background()
	store, pool, err := auth.OpenStore(ctx)
	require.NoError(t, err)
	pool.Close()
	svc := &auth.Service{Store: store}
	_, err = svc.ResolveSession(ctx, "not-a-session")
	require.ErrorIs(t, err, auth.ErrDBUnavailable)
	require.False(t, errors.Is(err, auth.ErrUnauthorized))
}

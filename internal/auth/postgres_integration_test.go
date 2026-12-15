//go:build integration

package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	appUser     = "geo_app"
	appPassword = "geo_app_dev_change_me"
)

var (
	ownerDSN string
	appDSN   string
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var cleanup func()
	var err error
	if env := os.Getenv("GEO_TEST_DATABASE_URL"); env != "" {
		ownerDSN = env
	} else {
		ownerDSN, cleanup, err = startPostGIS(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "integration postgres: %v\n", err)
			os.Exit(1)
		}
	}
	appDSN, err = withUser(ownerDSN, appUser, appPassword)
	if err != nil {
		fmt.Fprintf(os.Stderr, "app dsn: %v\n", err)
		os.Exit(1)
	}
	if err := waitReady(ctx, ownerDSN); err != nil {
		fmt.Fprintf(os.Stderr, "postgres ready: %v\n", err)
		if cleanup != nil {
			cleanup()
		}
		os.Exit(1)
	}
	if err := runMigrate(ctx, "up"); err != nil {
		fmt.Fprintf(os.Stderr, "migrate up: %v\n", err)
		if cleanup != nil {
			cleanup()
		}
		os.Exit(1)
	}
	code := m.Run()
	if cleanup != nil {
		cleanup()
	}
	os.Exit(code)
}

func TestEveryStoreMethodSurvivesNewPool(t *testing.T) {
	ctx := context.Background()
	resetOwners(t, ctx)
	pool := appPool(t, ctx)
	store := NewPostgresStore(pool)
	svc := testService(store)

	res, err := svc.Bootstrap(ctx, SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Bootstrap(ctx, SetupRequest{BootstrapToken: svc.BootstrapToken, DisplayName: "Other"}); !errors.Is(err, ErrAlreadySetup) {
		t.Fatalf("second bootstrap: %v", err)
	}
	st, err := store.GetSetupState(ctx)
	if err != nil || !st.Completed {
		t.Fatalf("setup %+v %v", st, err)
	}
	owner, err := store.GetOwner(ctx)
	if err != nil || owner.ID != res.OwnerID || owner.DisplayName != "Owner" {
		t.Fatalf("owner %+v %v", owner, err)
	}
	owner.DisplayName = "Renamed"
	owner.ThemePreference = "dark"
	owner.Settings = map[string]any{"units": "metric"}
	if err := store.UpdateOwner(ctx, *owner); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetOwnerByID(ctx, owner.ID)
	if err != nil || got.DisplayName != "Renamed" || got.Settings["units"] != "metric" {
		t.Fatalf("updated %+v %v", got, err)
	}
	creds, err := store.ListCredentials(ctx, owner.ID)
	if err != nil || len(creds) != 1 || creds[0].FriendlyName != "Primary passkey" {
		t.Fatalf("creds %+v %v", creds, err)
	}
	byID, err := store.GetCredentialByCredentialID(ctx, creds[0].CredentialID)
	if err != nil || byID.ID != creds[0].ID {
		t.Fatalf("credential lookup %+v %v", byID, err)
	}

	enroll, err := svc.StartEnrollment(ctx, owner.ID, EnrollStartRequest{Label: "Phone", Platform: "android"})
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := svc.ConfirmEnrollment(ctx, EnrollConfirmRequest{
		EnrollmentToken: enroll.EnrollmentToken,
		DevicePublicKey: EncodeB64([]byte("device-key")),
	})
	if err != nil {
		t.Fatal(err)
	}
	dev, err := store.GetDevice(ctx, confirmed.DeviceID)
	if err != nil || dev.Status != DeviceActive || len(dev.DeviceTokenHash) == 0 {
		t.Fatalf("device %+v %v", dev, err)
	}
	listed, err := store.ListDevices(ctx, owner.ID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("devices %+v %v", listed, err)
	}
	if _, err := svc.RevokeDevice(ctx, owner.ID, dev.ID); err != nil {
		t.Fatal(err)
	}

	exp := time.Now().UTC().Add(time.Minute)
	c := Ceremony{
		ID: uuid.NewString(), Kind: CeremonyLogin, OwnerID: owner.ID,
		Challenge: []byte("challenge"), ExpiresAt: exp, StepUp: false,
	}
	if err := store.SaveCeremony(ctx, c); err != nil {
		t.Fatal(err)
	}
	taken, err := store.TakeCeremony(ctx, c.ID)
	if err != nil || taken.OwnerID != owner.ID || string(taken.Challenge) != "challenge" {
		t.Fatalf("ceremony %+v %v", taken, err)
	}
	if _, err := store.TakeCeremony(ctx, c.ID); !errors.Is(err, ErrCeremonyExpired) {
		t.Fatalf("second take: %v", err)
	}

	sess, err := store.GetSessionByTokenHash(ctx, HashToken(res.SessionToken))
	if err != nil || sess.ID != res.SessionID {
		t.Fatalf("session %+v %v", sess, err)
	}
	stepUntil := time.Now().UTC().Add(5 * time.Minute)
	if err := store.SetStepUp(ctx, sess.ID, stepUntil); err != nil {
		t.Fatal(err)
	}
	newToken, _, err := svc.RotateRefresh(ctx, sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetSessionByTokenHash(ctx, HashToken(res.SessionToken)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("old token still valid: %v", err)
	}
	rotated, err := store.GetSessionByTokenHash(ctx, HashToken(newToken))
	if err != nil || rotated.StepUpExpiresAt == nil {
		t.Fatalf("rotated %+v %v", rotated, err)
	}
	if len(res.RecoveryCodes) == 0 {
		t.Fatal("no recovery codes")
	}
	if _, err := svc.ConsumeRecovery(ctx, res.RecoveryCodes[0]); err != nil {
		t.Fatal(err)
	}
	if err := store.ConsumeRecoveryCode(ctx, owner.ID, res.RecoveryCodes[0]); !errors.Is(err, ErrInvalidRecovery) {
		t.Fatalf("reuse recovery: %v", err)
	}
	sessions, err := store.ListSessions(ctx, owner.ID)
	if err != nil || len(sessions) < 2 {
		t.Fatalf("sessions %+v %v", sessions, err)
	}

	pool.Close()
	pool2 := appPool(t, ctx)
	store2 := NewPostgresStore(pool2)
	again, err := store2.GetSessionByTokenHash(ctx, HashToken(newToken))
	if err != nil || again.RevokedAt != nil || again.OwnerID != owner.ID || again.StepUpExpiresAt == nil {
		t.Fatalf("restart session %+v %v", again, err)
	}
	if err := store2.RevokeSession(ctx, again.ID); err != nil {
		t.Fatal(err)
	}
	revoked, err := store2.GetSessionByID(ctx, again.ID)
	if err != nil || revoked.RevokedAt == nil {
		t.Fatalf("revoked %+v %v", revoked, err)
	}
	creds2, err := store2.ListCredentials(ctx, owner.ID)
	if err != nil || len(creds2) != 1 || creds2[0].ID != creds[0].ID {
		t.Fatalf("restart creds %+v %v", creds2, err)
	}
	owner2, err := store2.GetOwner(ctx)
	if err != nil || owner2.DisplayName != "Renamed" {
		t.Fatalf("restart owner %+v %v", owner2, err)
	}
	st2, err := store2.GetSetupState(ctx)
	if err != nil || !st2.Completed {
		t.Fatalf("restart setup %+v %v", st2, err)
	}
}

func TestSaveCredentialUpsertsSignCountByRowID(t *testing.T) {
	ctx := context.Background()
	resetOwners(t, ctx)
	pool := appPool(t, ctx)
	store := NewPostgresStore(pool)
	svc := testService(store)
	res, err := svc.Bootstrap(ctx, SetupRequest{
		BootstrapToken: svc.BootstrapToken,
		DisplayName:    "Owner",
	})
	if err != nil {
		t.Fatal(err)
	}
	creds, err := store.ListCredentials(ctx, res.OwnerID)
	if err != nil || len(creds) != 1 {
		t.Fatalf("creds %+v %v", creds, err)
	}
	cred := creds[0]
	cred.SignCount = 4
	cred.PublicKey = []byte("updated-public-key")
	used := time.Now().UTC().Truncate(time.Microsecond)
	cred.LastUsedAt = &used
	if err := store.SaveCredential(ctx, cred); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetCredentialByCredentialID(ctx, cred.CredentialID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != cred.ID || got.SignCount != 4 || string(got.PublicKey) != "updated-public-key" {
		t.Fatalf("after first upsert %+v", got)
	}
	cred.SignCount = 9
	if err := store.SaveCredential(ctx, cred); err != nil {
		t.Fatal(err)
	}

	pool.Close()
	pool2 := appPool(t, ctx)
	store2 := NewPostgresStore(pool2)
	again, err := store2.GetCredentialByCredentialID(ctx, cred.CredentialID)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != cred.ID || again.SignCount != 9 || string(again.PublicKey) != "updated-public-key" {
		t.Fatalf("sign count did not survive restart %+v", again)
	}
	stale := *again
	stale.SignCount = 9
	stale.PublicKey = []byte("should-not-apply")
	if err := store2.SaveCredential(ctx, stale); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("equal non-zero sign count: %v", err)
	}
	stale.SignCount = 3
	if err := store2.SaveCredential(ctx, stale); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("decreased sign count: %v", err)
	}
	held, err := store2.GetCredentialByCredentialID(ctx, cred.CredentialID)
	if err != nil || held.SignCount != 9 || string(held.PublicKey) != "updated-public-key" {
		t.Fatalf("rejected update changed the row %+v %v", held, err)
	}
	zero := Credential{
		ID: uuid.NewString(), OwnerID: res.OwnerID, CredentialID: []byte("zero-counter"),
		PublicKey: []byte("pk"), FriendlyName: "zero", CreatedAt: time.Now().UTC(),
	}
	if err := store2.SaveCredential(ctx, zero); err != nil {
		t.Fatal(err)
	}
	zero.PublicKey = []byte("pk-again")
	zero.FriendlyName = "zero-again"
	if err := store2.SaveCredential(ctx, zero); err != nil {
		t.Fatalf("zero sign count replay: %v", err)
	}
	zeroGot, err := store2.GetCredentialByCredentialID(ctx, zero.CredentialID)
	if err != nil || zeroGot.SignCount != 0 || zeroGot.FriendlyName != "zero-again" || string(zeroGot.PublicKey) != "pk-again" {
		t.Fatalf("zero replay %+v %v", zeroGot, err)
	}
	listed, err := store2.ListCredentials(ctx, res.OwnerID)
	if err != nil || len(listed) != 2 {
		t.Fatalf("list %+v %v", listed, err)
	}
	admin := ownerConn(t, ctx)
	defer admin.Close(ctx)
	var rows int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials WHERE owner_id = $1::uuid`, res.OwnerID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("credential rows %d", rows)
	}
}

func TestRLSCrossOwnerAndForce(t *testing.T) {
	ctx := context.Background()
	resetOwners(t, ctx)
	ownerConn := ownerConn(t, ctx)
	defer ownerConn.Close(ctx)

	a := uuid.NewString()
	b := uuid.NewString()
	devA := uuid.NewString()
	devB := uuid.NewString()
	if _, err := ownerConn.Exec(ctx, `
		INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'A'), ($2::uuid, 'B')
	`, a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := ownerConn.Exec(ctx, `
		INSERT INTO devices (id, owner_id, name, platform, enrollment_state)
		VALUES ($1::uuid, $2::uuid, 'phone-a', 'android', 'enrolled'),
		       ($3::uuid, $4::uuid, 'phone-b', 'android', 'enrolled')
	`, devA, a, devB, b); err != nil {
		t.Fatal(err)
	}

	app, err := pgx.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)

	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, b); err != nil {
		t.Fatal(err)
	}
	var other, visible int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM devices WHERE owner_id = $1::uuid`, a).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if other != 0 || visible != 1 {
		t.Fatalf("guc set to B: other=%d visible=%d", other, visible)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var unset int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&unset); err != nil {
		t.Fatal(err)
	}
	if unset != 0 {
		t.Fatalf("guc unset saw %d devices", unset)
	}
	var unsetOwners int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM owners`).Scan(&unsetOwners); err != nil {
		t.Fatal(err)
	}
	if unsetOwners != 0 {
		t.Fatalf("guc unset saw %d owners", unsetOwners)
	}

	var super, bypass bool
	if err := ownerConn.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'geo_app'`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("geo_app rolsuper=%v rolbypassrls=%v", super, bypass)
	}
	var purge bool
	if err := ownerConn.QueryRow(ctx, `SELECT has_function_privilege('geo_app', 'retention_purge_trip_points(integer)', 'EXECUTE')`).Scan(&purge); err != nil {
		t.Fatal(err)
	}
	if purge {
		t.Fatal("geo_app can execute retention_purge_trip_points")
	}

	var forced, enabled int
	if err := ownerConn.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE c.relforcerowsecurity),
		       count(*) FILTER (WHERE c.relrowsecurity)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relname = ANY($1::text[])
	`, []string{
		"owners", "webauthn_credentials", "recovery_codes", "sessions", "devices",
		"geofences", "trips", "trip_points", "alerts", "consents", "audit_events",
		"camara_subscriptions", "camara_events_dedup", "webauthn_ceremonies",
	}).Scan(&forced, &enabled); err != nil {
		t.Fatal(err)
	}
	if forced != 14 || enabled != 14 {
		t.Fatalf("force=%d enabled=%d", forced, enabled)
	}

	// FORCE ROW LEVEL SECURITY applies to a non-superuser table owner.
	var migrationOwner string
	if err := ownerConn.QueryRow(ctx, `
		SELECT r.rolname FROM pg_class c
		JOIN pg_roles r ON r.oid = c.relowner
		WHERE c.relname = 'devices'
	`).Scan(&migrationOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := ownerConn.Exec(ctx, `CREATE ROLE geo_force_check LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD 'geo_force_check'`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = ownerConn.Exec(ctx, `ALTER TABLE devices OWNER TO `+pgIdent(migrationOwner))
		_, _ = ownerConn.Exec(ctx, `DROP ROLE IF EXISTS geo_force_check`)
	}()
	if _, err := ownerConn.Exec(ctx, `GRANT CONNECT ON DATABASE geo_sentinel TO geo_force_check`); err != nil {
		t.Fatal(err)
	}
	if _, err := ownerConn.Exec(ctx, `GRANT USAGE ON SCHEMA public TO geo_force_check`); err != nil {
		t.Fatal(err)
	}
	if _, err := ownerConn.Exec(ctx, `ALTER TABLE devices OWNER TO geo_force_check`); err != nil {
		t.Fatal(err)
	}
	forceDSN, err := withUser(ownerDSN, "geo_force_check", "geo_force_check")
	if err != nil {
		t.Fatal(err)
	}
	forceConn, err := pgx.Connect(ctx, forceDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer forceConn.Close(ctx)
	var asOwner int
	if err := forceConn.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&asOwner); err != nil {
		t.Fatal(err)
	}
	if asOwner != 0 {
		t.Fatalf("non-superuser table owner saw %d devices with FORCE RLS and no GUC", asOwner)
	}
}

func TestOpenStoreRejectsSuperuserAndAcceptsAppRole(t *testing.T) {
	ctx := context.Background()
	t.Setenv("DATABASE_URL", ownerDSN)
	store, pool, err := OpenStore(ctx)
	if pool != nil {
		pool.Close()
		t.Fatal("superuser pool kept")
	}
	if _, ok := store.(*MemoryStore); ok {
		t.Fatal("memory fallback for superuser url")
	}
	if !errors.Is(err, ErrDBUnavailable) || !errors.Is(err, ErrRoleBypassesRLS) {
		t.Fatalf("err %v", err)
	}

	t.Setenv("DATABASE_URL", appDSN)
	store, pool, err = OpenStore(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pool == nil {
		t.Fatal("nil pool")
	}
	defer pool.Close()
	if _, ok := store.(*PostgresStore); !ok {
		t.Fatalf("store %T", store)
	}
	if _, ok := store.(*MemoryStore); ok {
		t.Fatal("memory")
	}
}

func TestZZZMigrationDownThenUp(t *testing.T) {
	if os.Getenv("GEO_TEST_DATABASE_URL") != "" {
		t.Skip("destructive migrations are not run against a shared database")
	}
	ctx := context.Background()
	// `down` reverts only the latest migration. 014 drops the version default,
	// 013 drops the column, 012 resets row_security, and 011 drops geo_app.
	for range 4 {
		if err := runMigrate(ctx, "down"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if err := runMigrate(context.Background(), "up"); err != nil {
			t.Errorf("restore up: %v", err)
		}
	})
	conn := ownerConn(t, ctx)
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'geo_app')`).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("geo_app still exists after down")
	}
	var col bool
	if err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_name = 'sessions' AND column_name = 'step_up_expires_at'
		)`).Scan(&col); err != nil {
		t.Fatal(err)
	}
	if col {
		t.Fatal("step_up_expires_at still present")
	}
	var force bool
	if err := conn.QueryRow(ctx, `SELECT relforcerowsecurity FROM pg_class WHERE relname = 'devices'`).Scan(&force); err != nil {
		t.Fatal(err)
	}
	if !force {
		t.Fatal("down disabled FORCE ROW LEVEL SECURITY")
	}
	if err := runMigrate(ctx, "up"); err != nil {
		t.Fatal(err)
	}
	var super, bypass bool
	if err := conn.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'geo_app'`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("after up rolsuper=%v rolbypassrls=%v", super, bypass)
	}
}

func TestZZZGeofenceCacheVersionDown014Then013ThenUp(t *testing.T) {
	if os.Getenv("GEO_TEST_DATABASE_URL") != "" {
		t.Skip("destructive migrations are not run against a shared database")
	}
	ctx := context.Background()
	if err := runMigrate(ctx, "down"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runMigrate(context.Background(), "up"); err != nil {
			t.Errorf("restore up: %v", err)
		}
	})
	conn := ownerConn(t, ctx)
	defer conn.Close(ctx)

	var hasCol bool
	if err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'geofences' AND column_name = 'cache_version'
		)`).Scan(&hasCol); err != nil {
		t.Fatal(err)
	}
	if !hasCol {
		t.Fatal("014 down removed cache_version")
	}
	var colDefault *string
	if err := conn.QueryRow(ctx, `
		SELECT column_default FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'geofences' AND column_name = 'cache_version'
	`).Scan(&colDefault); err != nil {
		t.Fatal(err)
	}
	if colDefault != nil {
		t.Fatalf("014 down left default %q", *colDefault)
	}

	if err := runMigrate(ctx, "down"); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'geofences' AND column_name = 'cache_version'
		)`).Scan(&hasCol); err != nil {
		t.Fatal(err)
	}
	if hasCol {
		t.Fatal("013 down left cache_version")
	}
	var hasSeq bool
	if err := conn.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_class WHERE relkind = 'S' AND relname = 'geofence_cache_version_seq')
	`).Scan(&hasSeq); err != nil {
		t.Fatal(err)
	}
	if hasSeq {
		t.Fatal("013 down left geofence_cache_version_seq")
	}

	if err := runMigrate(ctx, "up"); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `
		SELECT column_default FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'geofences' AND column_name = 'cache_version'
	`).Scan(&colDefault); err != nil {
		t.Fatal(err)
	}
	if colDefault == nil || !strings.Contains(*colDefault, "nextval") {
		t.Fatalf("up default %v", colDefault)
	}
	ownerID := uuid.NewString()
	if _, err := conn.Exec(ctx, `INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'Version')`, ownerID); err != nil {
		t.Fatal(err)
	}
	var version int64
	if err := conn.QueryRow(ctx, `
		INSERT INTO geofences (owner_id, name, shape, center, radius_m, active)
		VALUES ($1::uuid, 'seed-like', 'circle', ST_GeogFromText('SRID=4326;POINT(-0.12 51.5)'), 100, true)
		RETURNING cache_version
	`, ownerID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version <= 0 {
		t.Fatalf("insert without cache_version returned %d", version)
	}
}

func testService(store Store) *Service {
	return &Service{
		Store:          store,
		BootstrapToken: "bootstrap-secret-test",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost"},
		SessionTTL:     time.Hour,
		StepUpTTL:      10 * time.Minute,
		CeremonyTTL:    5 * time.Minute,
		CookieName:     "geo_session",
	}
}

func resetOwners(t *testing.T, ctx context.Context) {
	t.Helper()
	conn := ownerConn(t, ctx)
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `TRUNCATE owners CASCADE`); err != nil {
		t.Fatal(err)
	}
}

func appPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	pool, err := newPool(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func ownerConn(t *testing.T, ctx context.Context) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func runMigrate(ctx context.Context, cmd string) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}
	c := exec.CommandContext(ctx, "go", "run", "./scripts", cmd)
	c.Dir = root
	c.Env = append(os.Environ(), "DATABASE_URL="+ownerDSN)
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

func repoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found from %s", wd)
		}
		dir = parent
	}
}

func withUser(dsn, user, password string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	u.User = url.UserPassword(user, password)
	return u.String(), nil
}

func pgIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func waitReady(ctx context.Context, dsn string) error {
	deadline := time.Now().Add(90 * time.Second)
	streak := 0
	var last error
	for time.Now().Before(deadline) {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		conn, err := pgx.Connect(cctx, dsn)
		if err == nil {
			var n int
			err = conn.QueryRow(cctx, `SELECT 1`).Scan(&n)
			_ = conn.Close(cctx)
		}
		cancel()
		if err == nil {
			streak++
			if streak >= 3 {
				return nil
			}
		} else {
			streak = 0
			last = err
		}
		time.Sleep(500 * time.Millisecond)
	}
	if last == nil {
		last = errors.New("timeout")
	}
	return last
}

func startPostGIS(ctx context.Context) (string, func(), error) {
	bin := "docker"
	if exec.Command("docker", "info").Run() != nil {
		bin = "sudo"
	}
	name := fmt.Sprintf("geo-wp02-pg-%d", os.Getpid())
	args := []string{"run", "-d", "--rm", "--name", name,
		"-e", "POSTGRES_USER=geo",
		"-e", "POSTGRES_PASSWORD=geo_dev_change_me",
		"-e", "POSTGRES_DB=geo_sentinel",
		"-p", "127.0.0.1::5432",
		"postgis/postgis:16-3.4",
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if bin == "sudo" {
		cmd = exec.CommandContext(ctx, "sudo", append([]string{"docker"}, args...)...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", nil, fmt.Errorf("docker run: %w: %s", err, out)
	}
	cleanup := func() {
		stop := exec.Command("docker", "rm", "-f", name)
		if bin == "sudo" {
			stop = exec.Command("sudo", "docker", "rm", "-f", name)
		}
		_ = stop.Run()
	}
	portCmd := exec.CommandContext(ctx, bin, "port", name, "5432")
	if bin == "sudo" {
		portCmd = exec.CommandContext(ctx, "sudo", "docker", "port", name, "5432")
	}
	portOut, err := portCmd.Output()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("docker port: %w", err)
	}
	line := strings.TrimSpace(strings.Split(string(portOut), "\n")[0])
	if i := strings.LastIndex(line, ":"); i >= 0 {
		line = line[i+1:]
	}
	dsn := fmt.Sprintf("postgres://geo:geo_dev_change_me@127.0.0.1:%s/geo_sentinel?sslmode=disable", strings.TrimSpace(line))
	return dsn, cleanup, nil
}

package auth

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRLSCrossOwnerAndPooledGUCReset(t *testing.T) {
	appDSN := os.Getenv("GEO_TEST_DATABASE_URL")
	adminDSN := os.Getenv("GEO_TEST_ADMIN_URL")
	if appDSN == "" || adminDSN == "" {
		t.Skip("GEO_TEST_DATABASE_URL and GEO_TEST_ADMIN_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)

	a := uuid.NewString()
	b := uuid.NewString()
	devA := uuid.NewString()
	devB := uuid.NewString()
	if _, err := admin.Exec(ctx, `
		INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'A'), ($2::uuid, 'B')
	`, a, b); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, `DELETE FROM owners WHERE id IN ($1::uuid, $2::uuid)`, a, b)
	if _, err := admin.Exec(ctx, `
		INSERT INTO devices (id, owner_id, name, platform, enrollment_state)
		VALUES ($1::uuid, $2::uuid, 'phone-a', 'android', 'enrolled'),
		       ($3::uuid, $4::uuid, 'phone-b', 'android', 'enrolled')
	`, devA, a, devB, b); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgxpool.ParseConfig(appDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.AfterRelease = func(conn *pgx.Conn) bool {
		resetCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, err := conn.Exec(resetCtx, `SELECT set_config('app.current_owner_id', '', false)`)
		return err == nil
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, false)`, a); err != nil {
		t.Fatal(err)
	}
	conn.Release()

	var leaked int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatalf("pooled connection kept owner GUC and saw %d devices", leaked)
	}

	tx, err := pool.Begin(ctx)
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
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&unset); err != nil {
		t.Fatal(err)
	}
	if unset != 0 {
		t.Fatalf("guc unset saw %d devices", unset)
	}

	var super, bypass bool
	if err := admin.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'geo_app'`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("geo_app rolsuper=%v rolbypassrls=%v", super, bypass)
	}
	var forced int
	if err := admin.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE c.relforcerowsecurity)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relname = ANY($1::text[])
	`, []string{
		"owners", "webauthn_credentials", "recovery_codes", "sessions", "devices",
		"geofences", "trips", "trip_points", "alerts", "consents", "audit_events",
		"camara_subscriptions", "camara_events_dedup", "webauthn_ceremonies", "camara_evidence",
	}).Scan(&forced); err != nil {
		t.Fatal(err)
	}
	if forced != 15 {
		t.Fatalf("FORCE RLS on %d tables, want 15", forced)
	}
}

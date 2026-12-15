package integration

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// TestAppRoleRLS proves the runtime role cannot bypass row-level security and
// cannot read or write another owner's rows. Skips unless both DSNs are set:
//
//	GEO_SUPER_DATABASE_URL  superuser used only to seed
//	GEO_APP_DATABASE_URL    geo_app (NOSUPERUSER NOBYPASSRLS)
func TestAppRoleRLS(t *testing.T) {
	superDSN := os.Getenv("GEO_SUPER_DATABASE_URL")
	appDSN := os.Getenv("GEO_APP_DATABASE_URL")
	if superDSN == "" || appDSN == "" {
		t.Skip("GEO_SUPER_DATABASE_URL and GEO_APP_DATABASE_URL required")
	}
	ctx := context.Background()
	super, err := pgx.Connect(ctx, superDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = super.Close(ctx) })

	app, err := pgx.Connect(ctx, appDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = app.Close(ctx) })

	var role string
	var isSuper, bypass bool
	require.NoError(t, app.QueryRow(ctx, `
		SELECT current_user, rolsuper, rolbypassrls
		FROM pg_roles WHERE rolname = current_user
	`).Scan(&role, &isSuper, &bypass))
	require.Equal(t, "geo_app", role)
	require.False(t, isSuper, "app role must not be superuser")
	require.False(t, bypass, "app role must not bypass RLS")

	const ownerA = "00000000-0000-4000-8000-0000000000a1"
	const ownerB = "00000000-0000-4000-8000-0000000000b2"
	const devA = "00000000-0000-4000-8000-0000000000d1"
	const devB = "00000000-0000-4000-8000-0000000000d2"
	_, err = super.Exec(ctx, `
		INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'owner-a'), ($2::uuid, 'owner-b')
		ON CONFLICT (id) DO NOTHING
	`, ownerA, ownerB)
	require.NoError(t, err)
	_, err = super.Exec(ctx, `
		INSERT INTO devices (id, owner_id, name, platform, enrollment_state)
		VALUES ($1::uuid, $2::uuid, 'a', 'web', 'enrolled'),
		       ($3::uuid, $4::uuid, 'b', 'web', 'enrolled')
		ON CONFLICT (id) DO NOTHING
	`, devA, ownerA, devB, ownerB)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = super.Exec(ctx, `DELETE FROM devices WHERE id IN ($1::uuid, $2::uuid)`, devA, devB)
		_, _ = super.Exec(ctx, `DELETE FROM owners WHERE id IN ($1::uuid, $2::uuid)`, ownerA, ownerB)
	})

	// No GUC: FORCE RLS hides every row.
	var n int
	require.NoError(t, app.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&n))
	require.Equal(t, 0, n, "geo_app without owner GUC must see no devices")

	tx, err := app.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerA)
	require.NoError(t, err)

	require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM devices`).Scan(&n))
	require.Equal(t, 1, n, "owner A must see only their device")

	var seen string
	require.NoError(t, tx.QueryRow(ctx, `SELECT id::text FROM devices`).Scan(&seen))
	require.Equal(t, devA, seen)

	// Cross-owner write is denied by WITH CHECK. Savepoint so the
	// statement error does not abort the rest of the proof.
	_, err = tx.Exec(ctx, `SAVEPOINT cross_owner`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `
		INSERT INTO devices (id, owner_id, name, platform, enrollment_state)
		VALUES ('00000000-0000-4000-8000-0000000000d3', $1::uuid, 'stolen', 'web', 'enrolled')
	`, ownerB)
	require.Error(t, err, "cross-owner insert must fail RLS")
	_, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_owner`)
	require.NoError(t, err)

	_, err = tx.Exec(ctx, `UPDATE devices SET name = 'hijack' WHERE id = $1::uuid`, devB)
	require.NoError(t, err)
	var updated int
	require.NoError(t, tx.QueryRow(ctx, `SELECT count(*) FROM devices WHERE name = 'hijack'`).Scan(&updated))
	require.Equal(t, 0, updated, "cross-owner update must not match")
}

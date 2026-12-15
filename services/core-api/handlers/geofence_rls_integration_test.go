//go:build integration

package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPersistGeofenceCommitsAndHonorsRLS(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ownerDSN, appDSN, cleanup := startGeoDB(t, ctx)
	defer cleanup()

	pool, err := pgxpool.New(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	ownerID := uuid.NewString()
	admin, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'Owner')`, ownerID); err != nil {
		t.Fatal(err)
	}

	radius := 150.0
	now := time.Now().UTC()
	api := &API{DB: pool}
	circle := Geofence{
		ID: uuid.NewString(), OwnerID: ownerID, Name: "Home",
		Center: &LatLng{Latitude: 51.5, Longitude: -0.12}, RadiusM: &radius,
		Geometry: GeoPolygon{Type: "Polygon", Coordinates: [][][]float64{{
			{-0.121, 51.501}, {-0.119, 51.501}, {-0.119, 51.502}, {-0.121, 51.501},
		}}},
		Triggers: []string{"enter", "exit"}, Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := api.persistGeofence(ctx, circle); err != nil {
		t.Fatal(err)
	}
	poly := Geofence{
		ID: uuid.NewString(), OwnerID: ownerID, Name: "Yard",
		Geometry: GeoPolygon{Type: "Polygon", Coordinates: [][][]float64{{
			{-0.13, 51.50}, {-0.11, 51.50}, {-0.11, 51.52}, {-0.13, 51.50},
		}}},
		Triggers: []string{"enter"}, Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := api.persistGeofence(ctx, poly); err != nil {
		t.Fatal(err)
	}
	var n, withGeom int
	if err := admin.QueryRow(ctx, `SELECT count(*), count(geom) FROM geofences`).Scan(&n, &withGeom); err != nil {
		t.Fatal(err)
	}
	if n != 2 || withGeom != 2 {
		t.Fatalf("rows=%d geom=%d", n, withGeom)
	}

	app, err := pgx.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close(ctx)
	var unset int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM geofences`).Scan(&unset); err != nil {
		t.Fatal(err)
	}
	if unset != 0 {
		t.Fatalf("unset guc saw %d", unset)
	}
	if _, err := api.deletePersistedGeofence(ctx, ownerID, circle.ID); err != nil {
		t.Fatal(err)
	}
	var active bool
	if err := admin.QueryRow(ctx, `SELECT active FROM geofences WHERE id = $1::uuid`, circle.ID).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if active {
		t.Fatal("delete discarded")
	}
}

// TestConcurrentGeofenceWritesDoNotDeadlock runs overlapping creates through
// OwnerTransaction. Each request sets app.current_owner_id on its own
// connection and commits before the cache lock is taken. A pool of two
// connections and more in-flight writes must finish.
func TestConcurrentGeofenceWritesDoNotDeadlock(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ownerDSN, appDSN, cleanup := startGeoDB(t, ctx)
	defer cleanup()

	ownerID := uuid.NewString()
	admin, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `INSERT INTO owners (id, display_name) VALUES ($1::uuid, 'Owner')`, ownerID); err != nil {
		t.Fatal(err)
	}

	cfg, err := pgxpool.ParseConfig(appDSN)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 2
	cfg.MinConns = 0
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	store := auth.NewPostgresStore(pool)
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := store.CreateSession(ctx, auth.Session{
		ID:        uuid.NewString(),
		OwnerID:   ownerID,
		TokenHash: hash,
		CreatedAt: now,
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	svc := &auth.Service{
		Store:      store,
		RPID:       "localhost",
		RPOrigins:  []string{"http://localhost"},
		SessionTTL: time.Hour,
		StepUpTTL:  10 * time.Minute,
		CookieName: "geo_session",
	}
	api := &API{Auth: svc, Store: store, DB: pool, Resources: NewResourceStore()}
	h := NewRouter(api, svc)

	const n = 6
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body, err := json.Marshal(map[string]any{
				"name": fmt.Sprintf("fence-%d", i),
				"center": map[string]any{
					"latitude":  51.5 + float64(i)*0.001,
					"longitude": -0.12,
				},
				"radius_m": 80 + float64(i),
				"enabled":  i%2 == 0,
			})
			if err != nil {
				errCh <- err
				return
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/geofences", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: "geo_session", Value: token})
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusCreated {
				errCh <- fmt.Errorf("create %d: status %d body %s", i, rr.Code, rr.Body.String())
			}
		}(i)
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("concurrent geofence writes deadlocked while holding the request transaction")
	}
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	if t.Failed() {
		return
	}

	list := api.Resources.ListGeofences(ownerID)
	if len(list) != n {
		t.Fatalf("memory has %d geofences", len(list))
	}
	disabled := 0
	for _, g := range list {
		if !g.Enabled {
			disabled++
		}
		var name string
		var active, enabled bool
		err := adminQuery(ctx, pool, ownerID, `
			SELECT name, active, COALESCE((metadata->>'enabled')::boolean, true)
			FROM geofences WHERE id = $1::uuid
		`, g.ID, &name, &active, &enabled)
		if err != nil {
			t.Fatal(err)
		}
		if name != g.Name || !active || enabled != g.Enabled {
			t.Fatalf("cache %s enabled=%v; database %s active=%v enabled=%v", g.Name, g.Enabled, name, active, enabled)
		}
	}
	if disabled != n/2 {
		t.Fatalf("disabled in cache = %d", disabled)
	}
	var unset int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM geofences`).Scan(&unset); err != nil {
		t.Fatal(err)
	}
	if unset != 0 {
		t.Fatalf("query without app.current_owner_id saw %d rows", unset)
	}
}

// adminQuery reads one geofence as the app role with the owner GUC set.
func adminQuery(ctx context.Context, pool *pgxpool.Pool, ownerID, sql string, id string, dest ...any) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	return tx.QueryRow(ctx, sql, id).Scan(dest...)
}

func startGeoDB(t *testing.T, ctx context.Context) (ownerDSN, appDSN string, cleanup func()) {
	t.Helper()
	if env := os.Getenv("GEO_TEST_DATABASE_URL"); env != "" {
		ownerDSN = env
		u, err := url.Parse(ownerDSN)
		if err != nil {
			t.Fatal(err)
		}
		u.User = url.UserPassword("geo_app", "geo_app_dev_change_me")
		appDSN = u.String()
		cleanup = func() {}
		root := moduleRoot(t)
		mig := exec.CommandContext(ctx, "go", "run", "./scripts", "up")
		mig.Dir = root
		mig.Env = append(os.Environ(), "DATABASE_URL="+ownerDSN)
		mout, err := mig.CombinedOutput()
		if err != nil {
			t.Fatalf("migrate: %v %s", err, mout)
		}
		return ownerDSN, appDSN, cleanup
	}
	bin := "docker"
	if exec.Command("docker", "info").Run() != nil {
		bin = "sudo"
	}
	name := fmt.Sprintf("geo-wp02-gf-%d", os.Getpid())
	args := []string{"run", "-d", "--rm", "--name", name,
		"-e", "POSTGRES_USER=geo", "-e", "POSTGRES_PASSWORD=geo_dev_change_me",
		"-e", "POSTGRES_DB=geo_sentinel", "-p", "127.0.0.1::5432", "postgis/postgis:16-3.4"}
	cmd := exec.CommandContext(ctx, bin, args...)
	if bin == "sudo" {
		cmd = exec.CommandContext(ctx, "sudo", append([]string{"docker"}, args...)...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker run: %v %s", err, out)
	}
	cleanup = func() {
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
		t.Fatal(err)
	}
	line := strings.TrimSpace(strings.Split(string(portOut), "\n")[0])
	port := line[strings.LastIndex(line, ":")+1:]
	ownerDSN = fmt.Sprintf("postgres://geo:geo_dev_change_me@127.0.0.1:%s/geo_sentinel?sslmode=disable", port)
	u, err := url.Parse(ownerDSN)
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	u.User = url.UserPassword("geo_app", "geo_app_dev_change_me")
	appDSN = u.String()

	deadline := time.Now().Add(90 * time.Second)
	var last error
	streak := 0
	for time.Now().Before(deadline) {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		conn, err := pgx.Connect(cctx, ownerDSN)
		if err == nil {
			err = conn.QueryRow(cctx, `SELECT 1`).Scan(new(int))
			_ = conn.Close(cctx)
		}
		cancel()
		if err == nil {
			streak++
			if streak >= 3 {
				last = nil
				break
			}
		} else {
			streak = 0
			last = err
		}
		time.Sleep(400 * time.Millisecond)
	}
	if last != nil || streak < 3 {
		cleanup()
		t.Fatalf("postgres: %v", last)
	}
	root := moduleRoot(t)
	mig := exec.CommandContext(ctx, "go", "run", "./scripts", "up")
	mig.Dir = root
	mig.Env = append(os.Environ(), "DATABASE_URL="+ownerDSN)
	mout, err := mig.CombinedOutput()
	if err != nil {
		cleanup()
		t.Fatalf("migrate: %v %s", err, mout)
	}
	return ownerDSN, appDSN, cleanup
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

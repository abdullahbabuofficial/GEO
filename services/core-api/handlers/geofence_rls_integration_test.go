//go:build integration

package handlers

import (
	"context"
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
	if err := api.persistGeofence(ctx, circle); err != nil {
		t.Fatal(err)
	}
	poly := Geofence{
		ID: uuid.NewString(), OwnerID: ownerID, Name: "Yard",
		Geometry: GeoPolygon{Type: "Polygon", Coordinates: [][][]float64{{
			{-0.13, 51.50}, {-0.11, 51.50}, {-0.11, 51.52}, {-0.13, 51.50},
		}}},
		Triggers: []string{"enter"}, Enabled: true, CreatedAt: now, UpdatedAt: now,
	}
	if err := api.persistGeofence(ctx, poly); err != nil {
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
	if err := api.deletePersistedGeofence(ctx, ownerID, circle.ID); err != nil {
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

func startGeoDB(t *testing.T, ctx context.Context) (ownerDSN, appDSN string, cleanup func()) {
	t.Helper()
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

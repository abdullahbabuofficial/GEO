package handlers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGeofenceCacheSkipsOlderSnapshot(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	base := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	newer := Geofence{ID: "g", OwnerID: "o", Name: "new", Enabled: true, UpdatedAt: base.Add(2 * time.Second)}
	older := Geofence{ID: "g", OwnerID: "o", Name: "old", Enabled: false, UpdatedAt: base}
	api.applyGeofenceCache(newer, newer.UpdatedAt, false)
	api.applyGeofenceCache(older, older.UpdatedAt, false)
	got, ok := api.resources().GetGeofence("o", "g")
	if !ok || got.Name != "new" || !got.Enabled {
		t.Fatalf("older snapshot overwrote cache: ok=%v name=%q enabled=%v", ok, got.Name, got.Enabled)
	}

	tomb := base.Add(3 * time.Second)
	api.applyGeofenceCache(newer, tomb, true)
	if _, ok := api.resources().GetGeofence("o", "g"); ok {
		t.Fatal("delete tombstone left the fence visible")
	}
	api.applyGeofenceCache(newer, newer.UpdatedAt, false)
	if _, ok := api.resources().GetGeofence("o", "g"); ok {
		t.Fatal("older snapshot resurrected a deleted fence")
	}

	back := Geofence{ID: "g", OwnerID: "o", Name: "back", Enabled: true, UpdatedAt: tomb.Add(time.Second)}
	api.applyGeofenceCache(back, back.UpdatedAt, false)
	got, ok = api.resources().GetGeofence("o", "g")
	if !ok || got.Name != "back" {
		t.Fatalf("newer write after tombstone: ok=%v name=%q", ok, got.Name)
	}

	// Force out-of-order applies from many goroutines. The highest version wins.
	const n = 32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ver := base.Add(time.Duration(i) * time.Millisecond)
			g := Geofence{ID: "race", OwnerID: "o", Name: fmt.Sprintf("v%d", i), Enabled: true, UpdatedAt: ver}
			api.applyGeofenceCache(g, ver, i%5 == 0)
		}(i)
	}
	wg.Wait()
	got, ok = api.resources().GetGeofence("o", "race")
	if !ok || got.Name != "v31" || !got.Enabled {
		t.Fatalf("out-of-order apply winner: ok=%v name=%q enabled=%v", ok, got.Name, got.Enabled)
	}
}

func TestScheduleGeofenceMemoryKeepsDisabledFence(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	ctx := auth.ContextWithCommitHooks(context.Background())
	g := Geofence{ID: "g1", OwnerID: "o1", Name: "home", Enabled: false}
	api.scheduleGeofenceMemory(ctx, g, false)
	if _, ok := api.resources().GetGeofence("o1", "g1"); ok {
		t.Fatal("fence visible before commit")
	}
	auth.RunTxDone(ctx, true)
	got, ok := api.resources().GetGeofence("o1", "g1")
	if !ok || got.Enabled || got.Name != "home" {
		t.Fatalf("after commit ok=%v enabled=%v name=%q", ok, got.Enabled, got.Name)
	}

	prev := got
	ctx = auth.ContextWithCommitHooks(context.Background())
	api.scheduleGeofenceMemory(ctx, Geofence{ID: "g1", OwnerID: "o1", Name: "renamed", Enabled: true}, false)
	auth.RunTxDone(ctx, false)
	got, ok = api.resources().GetGeofence("o1", "g1")
	if !ok || got.Name != prev.Name || got.Enabled {
		t.Fatalf("rollback changed cache to %+v", got)
	}

	ctx = auth.ContextWithCommitHooks(context.Background())
	api.scheduleGeofenceMemory(ctx, Geofence{ID: "g1", OwnerID: "o1"}, true)
	auth.RunTxDone(ctx, true)
	if _, ok := api.resources().GetGeofence("o1", "g1"); ok {
		t.Fatal("delete stayed in cache")
	}
}

func TestPersistGeofenceReturnsDatabaseError(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://geo_app:secret@127.0.0.1:1/geo_sentinel?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.ConnectTimeout = 500 * time.Millisecond
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	api := &API{DB: pool}
	radius := 100.0
	_, err = api.persistGeofence(context.Background(), Geofence{
		ID:      uuid.NewString(),
		OwnerID: uuid.NewString(),
		Name:    "Home",
		Center:  &LatLng{Latitude: 51.5, Longitude: -0.12},
		RadiusM: &radius,
		Geometry: GeoPolygon{
			Type:        "Polygon",
			Coordinates: [][][]float64{{{-0.12, 51.5}, {-0.12, 51.5}}},
		},
		Triggers: []string{"enter"},
		Enabled:  true,
	})
	if err == nil {
		t.Fatal("error discarded")
	}
	if !errors.Is(err, auth.ErrDBUnavailable) {
		t.Fatalf("err %v", err)
	}
}

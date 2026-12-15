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

func TestFreshTombstoneSurvivesVersionCap(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	prev := geofenceVersionCap
	geofenceVersionCap = 1
	t.Cleanup(func() { geofenceVersionCap = prev })

	api.applyGeofenceCache(Geofence{ID: "gone", OwnerID: "o", Name: "gone"}, 5, true)
	api.applyGeofenceCache(Geofence{ID: "live", OwnerID: "o", Name: "live", Enabled: true}, 1, false)
	if _, ok := api.fenceVersions["o\x00gone"]; !ok {
		t.Fatal("cap dropped an unexpired tombstone")
	}
	api.applyGeofenceCache(Geofence{ID: "gone", OwnerID: "o", Name: "gone", Enabled: true}, 4, false)
	if _, ok := api.resources().GetGeofence("o", "gone"); ok {
		t.Fatal("older snapshot resurrected a deleted fence after the cap check")
	}
}

func TestGeofenceTombstoneExpiresButHoldsWithinTTL(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	now := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	prev := geofenceNow
	geofenceNow = func() time.Time { return now }
	t.Cleanup(func() { geofenceNow = prev })

	live := Geofence{ID: "g", OwnerID: "o", Name: "new", Enabled: true}
	api.applyGeofenceCache(live, 2, false)
	api.applyGeofenceCache(live, 3, true)
	api.applyGeofenceCache(Geofence{ID: "g", OwnerID: "o", Name: "older", Enabled: true}, 2, false)
	if _, ok := api.resources().GetGeofence("o", "g"); ok {
		t.Fatal("older snapshot resurrected a fence inside the tombstone TTL")
	}
	if _, ok := api.fenceVersions["o\x00g"]; !ok {
		t.Fatal("tombstone dropped inside the TTL")
	}

	now = now.Add(geofenceTombstoneTTL + time.Second)
	api.applyGeofenceCache(Geofence{ID: "other", OwnerID: "o", Name: "sweep"}, 1, false)
	if _, ok := api.fenceVersions["o\x00g"]; ok {
		t.Fatal("expired tombstone still stored")
	}
}

func TestGeofenceCacheSkipsOlderSnapshot(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	newer := Geofence{ID: "g", OwnerID: "o", Name: "new", Enabled: true}
	older := Geofence{ID: "g", OwnerID: "o", Name: "old", Enabled: false}
	api.applyGeofenceCache(newer, 2, false)
	api.applyGeofenceCache(older, 1, false)
	got, ok := api.resources().GetGeofence("o", "g")
	if !ok || got.Name != "new" || !got.Enabled {
		t.Fatalf("older snapshot overwrote cache: ok=%v name=%q enabled=%v", ok, got.Name, got.Enabled)
	}

	api.applyGeofenceCache(newer, 3, true)
	if _, ok := api.resources().GetGeofence("o", "g"); ok {
		t.Fatal("delete tombstone left the fence visible")
	}
	api.applyGeofenceCache(newer, 2, false)
	if _, ok := api.resources().GetGeofence("o", "g"); ok {
		t.Fatal("create after delete resurrected the fence")
	}

	back := Geofence{ID: "g", OwnerID: "o", Name: "back", Enabled: true}
	api.applyGeofenceCache(back, 4, false)
	got, ok = api.resources().GetGeofence("o", "g")
	if !ok || got.Name != "back" {
		t.Fatalf("newer write after tombstone: ok=%v name=%q", ok, got.Name)
	}

	const n = 32
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			g := Geofence{ID: "race", OwnerID: "o", Name: fmt.Sprintf("v%d", i), Enabled: true}
			api.applyGeofenceCache(g, int64(i+1), i%5 == 0)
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

package handlers

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
	err = api.persistGeofence(context.Background(), Geofence{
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

//go:build integration

package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestOutOfOrderGeofenceCacheApplyMatchesLastCommit is the ordering contract
// for the process cache. Two updates commit in order. The earlier update's
// cache write is applied after the later commit. The cache must still show
// the last committed row, not the stale snapshot.
//
// On 8e0c2d9 the cache apply is "last callback wins", so this test fails.
// A monotonic or versioned apply should make it pass. Do not "fix" it by
// skipping the stale callback in the test.
func TestOutOfOrderGeofenceCacheApplyMatchesLastCommit(t *testing.T) {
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

	pool, err := pgxpool.New(ctx, appDSN)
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
		ID: uuid.NewString(), OwnerID: ownerID, TokenHash: hash, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	svc := &auth.Service{
		Store: store, RPID: "localhost", RPOrigins: []string{"http://localhost"},
		SessionTTL: time.Hour, CookieName: "geo_session",
	}
	api := &API{Auth: svc, Store: store, DB: pool, Resources: NewResourceStore()}
	h := NewRouter(api, svc)
	cookie := &http.Cookie{Name: "geo_session", Value: token}

	created := geofenceJSON(t, h, http.MethodPost, "/api/v1/geofences", map[string]any{
		"name": "base", "center": map[string]any{"latitude": 51.5, "longitude": -0.12}, "radius_m": 100,
	}, cookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	var fence struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &fence); err != nil || fence.ID == "" {
		t.Fatalf("id %v %s", err, created.Body.String())
	}

	// Later commit: name=newer. This is the row the database must keep.
	later := geofenceJSON(t, h, http.MethodPatch, "/api/v1/geofences/"+fence.ID, map[string]any{"name": "newer"}, cookie)
	if later.Code != http.StatusOK {
		t.Fatalf("later update %d %s", later.Code, later.Body.String())
	}
	var dbName string
	if err := admin.QueryRow(ctx, `SELECT name FROM geofences WHERE id = $1::uuid`, fence.ID).Scan(&dbName); err != nil {
		t.Fatal(err)
	}
	if dbName != "newer" {
		t.Fatalf("database name %q", dbName)
	}

	// Earlier update's cache callback runs after that later commit.
	// The snapshot is the name that commit wrote, which is now stale.
	stale := auth.ContextWithCommitHooks(context.Background())
	api.scheduleGeofenceMemory(stale, Geofence{
		ID: fence.ID, OwnerID: ownerID, Name: "older", Enabled: true,
		RadiusM: floatPtr(100),
	}, false)
	auth.RunTxDone(stale, true)

	got, ok := api.Resources.GetGeofence(ownerID, fence.ID)
	if !ok {
		t.Fatal("cache lost the geofence")
	}
	if got.Name != dbName {
		t.Fatalf("out-of-order cache apply: cache %q, last committed row %q", got.Name, dbName)
	}
}

func floatPtr(v float64) *float64 { return &v }

func geofenceJSON(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

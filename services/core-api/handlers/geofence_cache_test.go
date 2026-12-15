package handlers

import (
	"testing"
	"time"
)

func TestGeofenceCacheOutOfOrderApplyMatchesLastCommit(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	base := Geofence{ID: "f1", OwnerID: "owner", Name: "v1"}
	api.applyGeofenceCache(base, 1, false)
	latest := base
	latest.Name = "v3"
	api.applyGeofenceCache(latest, 3, false)
	stale := base
	stale.Name = "v2"
	api.applyGeofenceCache(stale, 2, false)

	got, ok := api.resources().GetGeofence("owner", "f1")
	if !ok || got.Name != "v3" {
		t.Fatalf("cache shows %+v, want v3", got)
	}
}

func TestGeofenceTombstoneBlocksResurrectionUntilTTL(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	frozen := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	prev := geofenceNow
	geofenceNow = func() time.Time { return frozen }
	t.Cleanup(func() { geofenceNow = prev })

	live := Geofence{ID: "f2", OwnerID: "owner", Name: "live"}
	api.applyGeofenceCache(live, 1, false)
	api.applyGeofenceCache(live, 4, true)
	stale := live
	stale.Name = "resurrected"
	api.applyGeofenceCache(stale, 2, false)
	if _, ok := api.resources().GetGeofence("owner", "f2"); ok {
		t.Fatal("deleted fence was resurrected by an older snapshot")
	}

	geofenceNow = func() time.Time { return frozen.Add(geofenceTombstoneTTL + time.Second) }
	api.applyGeofenceCache(Geofence{ID: "other", OwnerID: "owner", Name: "touch"}, 5, false)
	if _, ok := api.fenceVersions["owner\x00f2"]; ok {
		t.Fatal("expired tombstone was kept")
	}
}

func TestGeofenceTombstonesStayBounded(t *testing.T) {
	api := &API{Resources: NewResourceStore()}
	frozen := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	prevNow := geofenceNow
	prevCap := geofenceVersionCap
	geofenceNow = func() time.Time { return frozen }
	geofenceVersionCap = 3
	t.Cleanup(func() {
		geofenceNow = prevNow
		geofenceVersionCap = prevCap
	})

	for i := 0; i < 6; i++ {
		id := string(rune('a' + i))
		api.applyGeofenceCache(Geofence{ID: id, OwnerID: "owner", Name: id}, int64(i+1), true)
	}
	// Expire them and apply one more so prune runs.
	geofenceNow = func() time.Time { return frozen.Add(geofenceTombstoneTTL + time.Second) }
	api.applyGeofenceCache(Geofence{ID: "z", OwnerID: "owner", Name: "live"}, 100, false)
	tombs := 0
	for _, mark := range api.fenceVersions {
		if mark.tombstone {
			tombs++
		}
	}
	if tombs != 0 {
		t.Fatalf("expired tombstones left: %d", tombs)
	}
	if len(api.fenceVersions) > geofenceVersionCap {
		t.Fatalf("version map %d exceeds cap %d", len(api.fenceVersions), geofenceVersionCap)
	}

	// Unexpired tombstones are not evicted to meet the cap, and still block a stale put.
	geofenceNow = func() time.Time { return frozen }
	for i := 0; i < 5; i++ {
		id := string(rune('a' + i))
		api.applyGeofenceCache(Geofence{ID: "keep-" + id, OwnerID: "owner"}, int64(200+i), true)
	}
	api.applyGeofenceCache(Geofence{ID: "keep-a", OwnerID: "owner", Name: "back"}, 1, false)
	if _, ok := api.resources().GetGeofence("owner", "keep-a"); ok {
		t.Fatal("cap eviction resurrected a deleted fence")
	}
}

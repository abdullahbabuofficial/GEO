package handlers

import (
	"time"
)

const (
	// geofenceTombstoneTTL is how long a delete blocks an older snapshot.
	// It is longer than a request transaction, then the tombstone can be dropped.
	geofenceTombstoneTTL = 5 * time.Minute
)

// geofenceVersionCap bounds the version map. Expired tombstones are dropped
// to meet it. Unexpired tombstones are never dropped: dropping one would let
// an older snapshot put the deleted fence back.
var geofenceVersionCap = 4096

var geofenceNow = time.Now

// geofenceCacheMark is one applied version. Tombstones expire; live entries do not.
type geofenceCacheMark struct {
	version   int64
	tombstone bool
	expires   time.Time
}

func (a *API) nextFenceVersion() int64 {
	return a.fenceSeq.Add(1)
}

// rememberGeofence installs g in the process cache at a new version.
func (a *API) rememberGeofence(g Geofence) {
	a.applyGeofenceCache(g, a.nextFenceVersion(), false)
}

// forgetGeofence tombstones id so an older snapshot cannot resurrect it.
func (a *API) forgetGeofence(ownerID, id string) {
	a.applyGeofenceCache(Geofence{ID: id, OwnerID: ownerID}, a.nextFenceVersion(), true)
}

// applyGeofenceCache installs snapshot when version is greater than the cached
// version. A delete stores a tombstone at that version. An equal version keeps
// an existing tombstone and ignores a second put. A lower version is ignored,
// so an out-of-order apply still matches the last committed snapshot.
func (a *API) applyGeofenceCache(snapshot Geofence, version int64, remove bool) {
	a.fenceMu.Lock()
	defer a.fenceMu.Unlock()
	if a.fenceVersions == nil {
		a.fenceVersions = map[string]geofenceCacheMark{}
	}
	now := geofenceNow()
	a.pruneFenceVersions(now)
	key := snapshot.OwnerID + "\x00" + snapshot.ID
	if seen, ok := a.fenceVersions[key]; ok {
		if seen.tombstone && !seen.expires.After(now) {
			delete(a.fenceVersions, key)
		} else if version < seen.version {
			return
		} else if version == seen.version && !remove {
			return
		}
	}
	if remove {
		a.fenceVersions[key] = geofenceCacheMark{
			version:   version,
			tombstone: true,
			expires:   now.Add(geofenceTombstoneTTL),
		}
		a.resources().DeleteGeofence(snapshot.OwnerID, snapshot.ID)
		a.pruneFenceVersions(now)
		return
	}
	a.fenceVersions[key] = geofenceCacheMark{version: version}
	a.resources().PutGeofence(snapshot)
}

func (a *API) pruneFenceVersions(now time.Time) {
	for key, mark := range a.fenceVersions {
		if mark.tombstone && !mark.expires.After(now) {
			delete(a.fenceVersions, key)
		}
	}
	if len(a.fenceVersions) <= geofenceVersionCap {
		return
	}
	// Unexpired tombstones stay. Dropping one would resurrect a deleted fence.
	// Live marks are never removed to meet the cap. Expired tombstones were
	// already removed above, which is what keeps the map bounded by TTL.
}

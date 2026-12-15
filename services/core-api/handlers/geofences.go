package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// geofenceCacheMu covers only the cache refresh after the request transaction
// has committed and released its connection.
const (
	// geofenceTombstoneTTL is how long a delete blocks an older snapshot.
	// It is longer than a request transaction, then the tombstone can be dropped.
	geofenceTombstoneTTL = 5 * time.Minute
)

// geofenceVersionCap is the size at which expired tombstones are the only
// extra cleanup. Unexpired tombstones are never dropped to meet it.
var geofenceVersionCap = 4096

var (
	geofenceCacheMu    sync.Mutex
	memoryFenceVersion atomic.Int64
	geofenceNow        = time.Now
)

// geofenceCacheMark is one applied version. Tombstones expire; live entries do not.
type geofenceCacheMark struct {
	version   int64
	tombstone bool
	expires   time.Time
}

type geofenceCreateBody struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Geometry    *GeoPolygon `json:"geometry"`
	Center      *LatLng     `json:"center"`
	RadiusM     *float64    `json:"radius_m"`
	Triggers    []string    `json:"triggers"`
	Enabled     *bool       `json:"enabled"`
}

type geofenceUpdateBody struct {
	Name        *string     `json:"name"`
	Description *string     `json:"description"`
	Geometry    *GeoPolygon `json:"geometry"`
	Center      *LatLng     `json:"center"`
	RadiusM     *float64    `json:"radius_m"`
	Triggers    []string    `json:"triggers"`
	Enabled     *bool       `json:"enabled"`
}

func (a *API) resources() *ResourceStore {
	if a.Resources == nil {
		a.Resources = NewResourceStore()
	}
	return a.Resources
}

// ListGeofences returns owner geofences (OpenAPI: { "geofences": [...] }).
func (a *API) ListGeofences(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := a.ensureOwnerGeofences(r.Context(), sess.OwnerID); err != nil {
		writePersistError(w, err)
		return
	}
	list := a.resources().ListGeofences(sess.OwnerID)
	writeJSON(w, http.StatusOK, map[string]any{"geofences": list})
}

// CreateGeofence creates a geofence with circle (center+radius) or polygon geometry.
func (a *API) CreateGeofence(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body geofenceCreateBody
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid_json"},
		})
		return
	}
	g, errMsg := buildGeofence(sess.OwnerID, body)
	if errMsg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": errMsg},
		})
		return
	}
	version, err := a.persistGeofence(r.Context(), g)
	if err != nil {
		log.Printf("geofence persist failed")
		writePersistError(w, err)
		return
	}
	g.cacheVersion = version
	a.scheduleGeofenceMemory(r.Context(), g, false)
	writeJSON(w, http.StatusCreated, g)
}

// GetGeofence returns one geofence.
func (a *API) GetGeofence(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if err := a.ensureOwnerGeofences(r.Context(), sess.OwnerID); err != nil {
		writePersistError(w, err)
		return
	}
	g, ok := a.resources().GetGeofence(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// UpdateGeofence patches geofence fields.
func (a *API) UpdateGeofence(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if err := a.ensureOwnerGeofences(r.Context(), sess.OwnerID); err != nil {
		writePersistError(w, err)
		return
	}
	g, ok := a.resources().GetGeofence(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	var body geofenceUpdateBody
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid_json"},
		})
		return
	}
	if body.Name != nil {
		g.Name = *body.Name
	}
	if body.Description != nil {
		g.Description = *body.Description
	}
	if body.Triggers != nil {
		g.Triggers = body.Triggers
	}
	if body.Enabled != nil {
		g.Enabled = *body.Enabled
	}
	if body.Geometry != nil || body.Center != nil || body.RadiusM != nil {
		created, errMsg := buildGeofence(sess.OwnerID, geofenceCreateBody{
			Name:        g.Name,
			Description: g.Description,
			Geometry:    body.Geometry,
			Center:      firstNonNilCenter(body.Center, g.Center),
			RadiusM:     firstNonNilRadius(body.RadiusM, g.RadiusM),
			Triggers:    g.Triggers,
			Enabled:     &g.Enabled,
		})
		if errMsg != "" && body.Geometry == nil && (body.Center != nil || body.RadiusM != nil) {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": errMsg},
			})
			return
		}
		if errMsg == "" {
			created.ID = g.ID
			created.CreatedAt = g.CreatedAt
			g = created
		} else if body.Geometry != nil {
			g.Geometry = *body.Geometry
		}
	}
	g.UpdatedAt = time.Now().UTC()
	version, err := a.persistGeofence(r.Context(), g)
	if errors.Is(err, auth.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	if err != nil {
		log.Printf("geofence persist failed")
		writePersistError(w, err)
		return
	}
	g.cacheVersion = version
	a.scheduleGeofenceMemory(r.Context(), g, false)
	writeJSON(w, http.StatusOK, g)
}

// DeleteGeofence soft-deletes (removes from store) a geofence.
func (a *API) DeleteGeofence(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if err := a.ensureOwnerGeofences(r.Context(), sess.OwnerID); err != nil {
		writePersistError(w, err)
		return
	}
	g, ok := a.resources().GetGeofence(sess.OwnerID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	version, err := a.deletePersistedGeofence(r.Context(), sess.OwnerID, id)
	if err != nil {
		log.Printf("geofence delete persist failed")
		writePersistError(w, err)
		return
	}
	g.cacheVersion = version
	a.scheduleGeofenceMemory(r.Context(), g, true)
	w.WriteHeader(http.StatusNoContent)
}

func buildGeofence(ownerID string, body geofenceCreateBody) (Geofence, string) {
	if body.Name == "" {
		return Geofence{}, "name is required"
	}
	triggers := body.Triggers
	if len(triggers) == 0 {
		triggers = []string{"enter", "exit"}
	}
	for _, t := range triggers {
		if t != "enter" && t != "exit" {
			return Geofence{}, "triggers must be enter and/or exit"
		}
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}

	var geom GeoPolygon
	var center *LatLng
	var radius *float64

	switch {
	case body.Geometry != nil && body.Geometry.Type == "Polygon" && len(body.Geometry.Coordinates) > 0:
		geom = *body.Geometry
		if body.Center != nil {
			center = body.Center
		}
		if body.RadiusM != nil {
			radius = body.RadiusM
		}
	case body.Center != nil && body.RadiusM != nil && *body.RadiusM > 0:
		center = body.Center
		radius = body.RadiusM
		geom = GeoPolygon{
			Type:        "Polygon",
			Coordinates: geospatial.CircleRingCoords(center.Latitude, center.Longitude, *radius, 32),
		}
	default:
		return Geofence{}, "geometry polygon or center+radius_m required"
	}

	now := time.Now().UTC()
	return Geofence{
		ID:          uuid.NewString(),
		OwnerID:     ownerID,
		Name:        body.Name,
		Description: body.Description,
		Geometry:    geom,
		Center:      center,
		RadiusM:     radius,
		Triggers:    triggers,
		Enabled:     enabled,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, ""
}

func firstNonNilCenter(a, b *LatLng) *LatLng {
	if a != nil {
		return a
	}
	return b
}

func firstNonNilRadius(a, b *float64) *float64 {
	if a != nil {
		return a
	}
	return b
}

// persistGeofence writes the fence in the request transaction with
// app.current_owner_id set. The returned version is nextval of
// geofence_cache_version_seq inside that statement. A failed insert is returned.
func (a *API) persistGeofence(ctx context.Context, g Geofence) (int64, error) {
	if a.DB == nil && auth.TxFromContext(ctx) == nil {
		return memoryFenceVersion.Add(1), nil
	}
	shape := "polygon"
	var lat, lon, radius any
	if g.Center != nil && g.RadiusM != nil {
		shape = "circle"
		lat = g.Center.Latitude
		lon = g.Center.Longitude
		radius = *g.RadiusM
	}
	var geojson any
	if g.Geometry.Type != "" && len(g.Geometry.Coordinates) > 0 {
		raw, err := json.Marshal(g.Geometry)
		if err != nil {
			return 0, err
		}
		geojson = string(raw)
	}
	var version int64
	err := auth.ExecInOwnerTx(ctx, a.DB, g.OwnerID, func(ctx context.Context, q auth.Querier) error {
		err := q.QueryRow(ctx, `
			INSERT INTO geofences (
				id, owner_id, name, shape, center, radius_m, geom, active, metadata, created_at, updated_at, cache_version
			)
			VALUES (
				$1::uuid, $2::uuid, $3, $4::geofence_shape,
				CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($6::float8, $5::float8), 4326)::geography END,
				$7,
				CASE WHEN $12::text IS NULL THEN NULL ELSE ST_GeomFromGeoJSON($12)::geography END,
				true,
				jsonb_build_object('description', $9::text, 'triggers', to_jsonb($10::text[]), 'enabled', $8::bool),
				$11, clock_timestamp(), nextval('geofence_cache_version_seq')
			)
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				shape = EXCLUDED.shape,
				center = EXCLUDED.center,
				radius_m = EXCLUDED.radius_m,
				geom = EXCLUDED.geom,
				active = true,
				updated_at = clock_timestamp(),
				cache_version = nextval('geofence_cache_version_seq'),
				metadata = EXCLUDED.metadata
			WHERE geofences.active
			RETURNING cache_version
		`, g.ID, g.OwnerID, g.Name, shape, lat, lon, radius, g.Enabled, g.Description, g.Triggers, g.CreatedAt, geojson).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.ErrNotFound
		}
		return err
	})
	return version, err
}

// ensureOwnerGeofences copies active Postgres rows into the process cache.
// A newer tombstone is left in place, so a restart can see committed fences
// without undoing a delete from this process.
func (a *API) ensureOwnerGeofences(ctx context.Context, ownerID string) error {
	if a.DB == nil && auth.TxFromContext(ctx) == nil {
		return nil
	}
	var loaded []Geofence
	err := auth.ExecInOwnerTx(ctx, a.DB, ownerID, func(ctx context.Context, q auth.Querier) error {
		rows, err := q.Query(ctx, `
			SELECT id::text, name,
			       COALESCE(metadata->>'description', ''),
			       CASE WHEN center IS NULL THEN NULL ELSE ST_Y(center::geometry) END,
			       CASE WHEN center IS NULL THEN NULL ELSE ST_X(center::geometry) END,
			       radius_m,
			       CASE WHEN geom IS NULL THEN NULL ELSE ST_AsGeoJSON(geom::geometry) END,
			       COALESCE((metadata->>'enabled')::boolean, true),
			       created_at, updated_at, cache_version,
			       COALESCE(metadata->'triggers', '[]'::jsonb)
			FROM geofences
			WHERE active
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var g Geofence
			var lat, lon, radius *float64
			var geojson *string
			var triggersRaw []byte
			if err := rows.Scan(
				&g.ID, &g.Name, &g.Description, &lat, &lon, &radius, &geojson,
				&g.Enabled, &g.CreatedAt, &g.UpdatedAt, &g.cacheVersion, &triggersRaw,
			); err != nil {
				return err
			}
			g.OwnerID = ownerID
			if lat != nil && lon != nil {
				g.Center = &LatLng{Latitude: *lat, Longitude: *lon}
			}
			g.RadiusM = radius
			if geojson != nil && *geojson != "" {
				if err := json.Unmarshal([]byte(*geojson), &g.Geometry); err != nil {
					return err
				}
			}
			if len(triggersRaw) > 0 {
				_ = json.Unmarshal(triggersRaw, &g.Triggers)
			}
			loaded = append(loaded, g)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for _, g := range loaded {
		a.applyGeofenceCache(g, g.cacheVersion, false)
	}
	return nil
}

func (a *API) deletePersistedGeofence(ctx context.Context, ownerID, id string) (int64, error) {
	if a.DB == nil && auth.TxFromContext(ctx) == nil {
		return memoryFenceVersion.Add(1), nil
	}
	var version int64
	err := auth.ExecInOwnerTx(ctx, a.DB, ownerID, func(ctx context.Context, q auth.Querier) error {
		err := q.QueryRow(ctx, `
			UPDATE geofences
			SET active = false,
			    updated_at = clock_timestamp(),
			    cache_version = nextval('geofence_cache_version_seq')
			WHERE id = $1::uuid
			RETURNING cache_version
		`, id).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return q.QueryRow(ctx, `SELECT nextval('geofence_cache_version_seq')`).Scan(&version)
		}
		return err
	})
	return version, err
}

// scheduleGeofenceMemory applies the request snapshot after the request
// transaction commits and its connection is back in the pool. The cache lock
// is not held while that transaction is open.
func (a *API) scheduleGeofenceMemory(ctx context.Context, snapshot Geofence, remove bool) {
	version := snapshot.cacheVersion
	apply := func(committed bool) {
		if !committed {
			return
		}
		a.applyGeofenceCache(snapshot, version, remove)
	}
	if auth.HasCommitHooks(ctx) {
		auth.OnTxDone(ctx, apply)
		return
	}
	apply(true)
}

// applyGeofenceCache installs snapshot when version is greater than the cached
// version. version is geofences.cache_version from nextval, so two writes in
// one transaction cannot tie. A delete stores a tombstone at that version.
// An equal version keeps an existing tombstone and ignores a second put.
func (a *API) applyGeofenceCache(snapshot Geofence, version int64, remove bool) {
	geofenceCacheMu.Lock()
	defer geofenceCacheMu.Unlock()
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
	// Unexpired tombstones stay. Dropping one would let an older snapshot
	// put the deleted fence back. Live marks are never removed.
}

func writePersistError(w http.ResponseWriter, err error) {
	if errors.Is(err, auth.ErrDBUnavailable) {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error": map[string]any{"code": "internal_error", "message": "could not store geofence"},
	})
}

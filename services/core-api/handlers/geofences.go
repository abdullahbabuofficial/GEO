package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// geofenceCacheMu serializes refreshes of the in-memory geofence map.
// Each refresh reads the committed row, so a slower hook cannot overwrite a
// later commit with the snapshot from its own request.
var geofenceCacheMu sync.Mutex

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
	if err := a.persistGeofence(r.Context(), g); err != nil {
		log.Printf("geofence persist failed")
		writePersistError(w, err)
		return
	}
	auth.AfterCommit(r.Context(), func() { a.rememberGeofence(g, false) })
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
	if err := a.persistGeofence(r.Context(), g); err != nil {
		log.Printf("geofence persist failed")
		writePersistError(w, err)
		return
	}
	auth.AfterCommit(r.Context(), func() { a.rememberGeofence(g, false) })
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
	if _, ok := a.resources().GetGeofence(sess.OwnerID, id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	if err := a.deletePersistedGeofence(r.Context(), sess.OwnerID, id); err != nil {
		log.Printf("geofence delete persist failed")
		writePersistError(w, err)
		return
	}
	auth.AfterCommit(r.Context(), func() { a.rememberGeofence(Geofence{ID: id, OwnerID: sess.OwnerID}, true) })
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
// app.current_owner_id set. A failed insert is returned to the caller.
func (a *API) persistGeofence(ctx context.Context, g Geofence) error {
	if a.DB == nil && auth.TxFromContext(ctx) == nil {
		return nil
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
			return err
		}
		geojson = string(raw)
	}
	return auth.ExecInOwnerTx(ctx, a.DB, g.OwnerID, func(ctx context.Context, q auth.Querier) error {
		_, err := q.Exec(ctx, `
			INSERT INTO geofences (id, owner_id, name, shape, center, radius_m, geom, active, metadata, created_at, updated_at)
			VALUES (
				$1::uuid, $2::uuid, $3, $4::geofence_shape,
				CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($6::float8, $5::float8), 4326)::geography END,
				$7,
				CASE WHEN $13::text IS NULL THEN NULL ELSE ST_GeomFromGeoJSON($13)::geography END,
				$8,
				jsonb_build_object('description', $9::text, 'triggers', to_jsonb($10::text[])),
				$11, $12
			)
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				shape = EXCLUDED.shape,
				center = EXCLUDED.center,
				radius_m = EXCLUDED.radius_m,
				geom = EXCLUDED.geom,
				active = EXCLUDED.active,
				updated_at = EXCLUDED.updated_at,
				metadata = EXCLUDED.metadata
		`, g.ID, g.OwnerID, g.Name, shape, lat, lon, radius, g.Enabled, g.Description, g.Triggers, g.CreatedAt, g.UpdatedAt, geojson)
		return err
	})
}

func (a *API) deletePersistedGeofence(ctx context.Context, ownerID, id string) error {
	if a.DB == nil && auth.TxFromContext(ctx) == nil {
		return nil
	}
	return auth.ExecInOwnerTx(ctx, a.DB, ownerID, func(ctx context.Context, q auth.Querier) error {
		_, err := q.Exec(ctx, `UPDATE geofences SET active = false, updated_at = now() WHERE id = $1::uuid`, id)
		return err
	})
}

// rememberGeofence updates the process map after the request transaction
// commits. With a pool it re-reads the row under geofenceCacheMu. Without a
// pool it applies the request snapshot, which is the only copy.
func (a *API) rememberGeofence(snapshot Geofence, remove bool) {
	geofenceCacheMu.Lock()
	defer geofenceCacheMu.Unlock()
	if a.DB == nil {
		if remove {
			a.resources().DeleteGeofence(snapshot.OwnerID, snapshot.ID)
			return
		}
		a.resources().PutGeofence(snapshot)
		return
	}
	g, ok, err := a.loadCommittedGeofence(snapshot.OwnerID, snapshot.ID)
	if err != nil {
		log.Printf("geofence cache refresh failed")
		return
	}
	if !ok {
		a.resources().DeleteGeofence(snapshot.OwnerID, snapshot.ID)
		return
	}
	a.resources().PutGeofence(g)
}

func (a *API) loadCommittedGeofence(ownerID, id string) (Geofence, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var g Geofence
	var found bool
	err := auth.ExecInOwnerTx(ctx, a.DB, ownerID, func(ctx context.Context, q auth.Querier) error {
		var lat, lon, radius *float64
		var geojson *string
		var triggersRaw []byte
		var active bool
		err := q.QueryRow(ctx, `
			SELECT name,
			       COALESCE(metadata->>'description', ''),
			       CASE WHEN center IS NULL THEN NULL ELSE ST_Y(center::geometry) END,
			       CASE WHEN center IS NULL THEN NULL ELSE ST_X(center::geometry) END,
			       radius_m,
			       CASE WHEN geom IS NULL THEN NULL ELSE ST_AsGeoJSON(geom::geometry) END,
			       active,
			       created_at,
			       updated_at,
			       COALESCE(metadata->'triggers', '[]'::jsonb)
			FROM geofences
			WHERE id = $1::uuid
		`, id).Scan(
			&g.Name, &g.Description, &lat, &lon, &radius, &geojson, &active, &g.CreatedAt, &g.UpdatedAt, &triggersRaw,
		)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !active) {
			return nil
		}
		if err != nil {
			return err
		}
		g.ID = id
		g.OwnerID = ownerID
		g.Enabled = true
		if lat != nil && lon != nil {
			g.Center = &LatLng{Latitude: *lat, Longitude: *lon}
		}
		if radius != nil {
			g.RadiusM = radius
		}
		if geojson != nil && *geojson != "" {
			if err := json.Unmarshal([]byte(*geojson), &g.Geometry); err != nil {
				return err
			}
		}
		if len(triggersRaw) > 0 {
			_ = json.Unmarshal(triggersRaw, &g.Triggers)
		}
		if len(g.Triggers) == 0 {
			g.Triggers = []string{"enter", "exit"}
		}
		found = true
		return nil
	})
	if err != nil {
		return Geofence{}, false, err
	}
	return g, found, nil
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

package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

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
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": map[string]any{"code": "internal_error", "message": "geofence_persist_failed"},
		})
		return
	}
	a.resources().PutGeofence(g)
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
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": map[string]any{"code": "internal_error", "message": "geofence_persist_failed"},
		})
		return
	}
	a.resources().PutGeofence(g)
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
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": map[string]any{"code": "internal_error", "message": "geofence_persist_failed"},
		})
		return
	}
	_ = a.resources().DeleteGeofence(sess.OwnerID, id)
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

// persistGeofence writes the geofence under the owner's RLS GUC.
// Polygon rows store geom (the table CHECK requires it). Circle rows store center and radius.
func (a *API) persistGeofence(ctx context.Context, g Geofence) error {
	if a.DB == nil {
		return nil
	}
	shape := "polygon"
	var lat, lon, radius any
	if g.Center != nil && g.RadiusM != nil && *g.RadiusM > 0 {
		shape = "circle"
		lat = g.Center.Latitude
		lon = g.Center.Longitude
		radius = *g.RadiusM
	}
	geomJSON, err := json.Marshal(g.Geometry)
	if err != nil {
		return err
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, g.OwnerID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO geofences (id, owner_id, name, shape, center, radius_m, geom, active, metadata, created_at, updated_at)
		VALUES (
			$1::uuid, $2::uuid, $3, $4::geofence_shape,
			CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($6::float8, $5::float8), 4326)::geography END,
			$7::float8,
			CASE WHEN $4::text = 'polygon' THEN ST_GeomFromGeoJSON($8)::geography ELSE NULL END,
			$9,
			jsonb_build_object('description', $10::text, 'triggers', to_jsonb($11::text[])),
			$12, $13
		)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			shape = EXCLUDED.shape,
			center = EXCLUDED.center,
			radius_m = EXCLUDED.radius_m,
			geom = EXCLUDED.geom,
			active = EXCLUDED.active,
			metadata = EXCLUDED.metadata,
			updated_at = EXCLUDED.updated_at
	`, g.ID, g.OwnerID, g.Name, shape, lat, lon, radius, string(geomJSON), g.Enabled, g.Description, g.Triggers, g.CreatedAt, g.UpdatedAt)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) deletePersistedGeofence(ctx context.Context, ownerID, id string) error {
	if a.DB == nil {
		return nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE geofences SET active = false, updated_at = now() WHERE id = $1::uuid`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

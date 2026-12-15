package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	a.initMu.Lock()
	defer a.initMu.Unlock()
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
	if a.DB != nil {
		list, err := a.listGeofencesDB(r.Context(), sess.OwnerID)
		if err != nil {
			writeGeofenceDBError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"geofences": list})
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
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	g, errMsg := buildGeofence(sess.OwnerID, body)
	if errMsg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": errMsg},
		})
		return
	}
	if a.DB != nil {
		if err := a.persistGeofenceDB(r.Context(), g); err != nil {
			writeGeofenceDBError(w, err)
			return
		}
	} else {
		a.rememberGeofence(g)
	}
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
	var (
		g  Geofence
		ok bool
	)
	if a.DB != nil {
		g, ok, err = a.getGeofenceDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeGeofenceDBError(w, err)
			return
		}
	} else {
		g, ok = a.resources().GetGeofence(sess.OwnerID, id)
	}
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
	var (
		g  Geofence
		ok bool
	)
	if a.DB != nil {
		g, ok, err = a.getGeofenceDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeGeofenceDBError(w, err)
			return
		}
	} else {
		g, ok = a.resources().GetGeofence(sess.OwnerID, id)
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	var body geofenceUpdateBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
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
		if errMsg != "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": errMsg},
			})
			return
		}
		created.ID = g.ID
		created.CreatedAt = g.CreatedAt
		g = created
	}
	g.UpdatedAt = time.Now().UTC()
	if a.DB != nil {
		if err := a.persistGeofenceDB(r.Context(), g); err != nil {
			writeGeofenceDBError(w, err)
			return
		}
	} else {
		a.rememberGeofence(g)
	}
	writeJSON(w, http.StatusOK, g)
}

// DeleteGeofence removes a geofence.
func (a *API) DeleteGeofence(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	if a.DB != nil {
		deleted, err := a.deleteGeofenceDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeGeofenceDBError(w, err)
			return
		}
		if !deleted {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": map[string]any{"code": "not_found", "message": "geofence not found"},
			})
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if _, ok := a.resources().GetGeofence(sess.OwnerID, id); !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "geofence not found"},
		})
		return
	}
	a.forgetGeofence(sess.OwnerID, id)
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
		normalized, errMsg := normalizePolygon(*body.Geometry)
		if errMsg != "" {
			return Geofence{}, errMsg
		}
		geom = normalized
		if body.Center != nil {
			center = body.Center
		}
		if body.RadiusM != nil {
			radius = body.RadiusM
		}
	case body.Center != nil && body.RadiusM != nil && *body.RadiusM > 0:
		if !validLatLng(body.Center.Latitude, body.Center.Longitude) {
			return Geofence{}, "invalid center coordinates"
		}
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

func validLatLng(lat, lon float64) bool {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) {
		return false
	}
	return lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

// normalizePolygon validates WGS84 polygon rings and auto-closes unclosed rings
// so every ring has >= 4 points with first == last.
func normalizePolygon(p GeoPolygon) (GeoPolygon, string) {
	if p.Type != "Polygon" || len(p.Coordinates) == 0 {
		return GeoPolygon{}, "geometry must be a GeoJSON Polygon with at least one ring"
	}
	rings := make([][][]float64, 0, len(p.Coordinates))
	for _, ring := range p.Coordinates {
		if len(ring) < 3 {
			return GeoPolygon{}, "polygon ring requires at least 3 distinct points"
		}
		copied := make([][]float64, 0, len(ring)+1)
		for _, pt := range ring {
			if len(pt) < 2 {
				return GeoPolygon{}, "polygon coordinate must have [lon, lat]"
			}
			lon, lat := pt[0], pt[1]
			if !validLatLng(lat, lon) {
				return GeoPolygon{}, "polygon coordinate out of WGS84 bounds"
			}
			copied = append(copied, []float64{lon, lat})
		}
		first := copied[0]
		last := copied[len(copied)-1]
		if first[0] != last[0] || first[1] != last[1] {
			copied = append(copied, []float64{first[0], first[1]})
		}
		if len(copied) < 4 {
			return GeoPolygon{}, "polygon ring requires at least 4 coordinates when closed"
		}
		rings = append(rings, copied)
	}
	return GeoPolygon{
		Type:        "Polygon",
		Coordinates: rings,
	}, ""
}

func polygonToWKT(p GeoPolygon) (string, error) {
	norm, errMsg := normalizePolygon(p)
	if errMsg != "" {
		return "", errors.New(errMsg)
	}
	var sb strings.Builder
	sb.WriteString("SRID=4326;POLYGON(")
	for ri, ring := range norm.Coordinates {
		if ri > 0 {
			sb.WriteString(",")
		}
		sb.WriteString("(")
		for pi, pt := range ring {
			if pi > 0 {
				sb.WriteString(",")
			}
			fmt.Fprintf(&sb, "%.8f %.8f", pt[0], pt[1])
		}
		sb.WriteString(")")
	}
	sb.WriteString(")")
	return sb.String(), nil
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

func (a *API) persistGeofenceDB(ctx context.Context, g Geofence) error {
	shape := "polygon"
	var lat, lon, radius, wkt any
	if g.Center != nil && g.RadiusM != nil && *g.RadiusM > 0 {
		shape = "circle"
		lat = g.Center.Latitude
		lon = g.Center.Longitude
		radius = *g.RadiusM
	} else {
		polyWKT, err := polygonToWKT(g.Geometry)
		if err != nil {
			return err
		}
		wkt = polyWKT
	}

	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, g.OwnerID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO geofences (id, owner_id, name, shape, center, radius_m, geom, active, metadata, created_at, updated_at)
		VALUES (
			$1::uuid, $2::uuid, $3, $4::geofence_shape,
			CASE WHEN $5::float8 IS NULL THEN NULL ELSE ST_SetSRID(ST_MakePoint($6::float8, $5::float8), 4326)::geography END,
			$7,
			CASE WHEN $8::text IS NULL THEN NULL ELSE ST_GeogFromText($8::text) END,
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
			updated_at = EXCLUDED.updated_at,
			metadata = EXCLUDED.metadata
	`, g.ID, g.OwnerID, g.Name, shape, lat, lon, radius, wkt, g.Enabled, g.Description, g.Triggers, g.CreatedAt, g.UpdatedAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *API) listGeofencesDB(ctx context.Context, ownerID string) ([]Geofence, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, owner_id::text, name, shape::text,
		       ST_Y(center::geometry), ST_X(center::geometry), radius_m,
		       ST_AsGeoJSON(geom), active, metadata, created_at, updated_at
		FROM geofences
		WHERE owner_id = $1::uuid
		ORDER BY created_at ASC
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Geofence, 0)
	for rows.Next() {
		g, err := scanGeofenceRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *API) getGeofenceDB(ctx context.Context, ownerID, id string) (Geofence, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Geofence{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Geofence{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Geofence{}, false, err
	}
	row := tx.QueryRow(ctx, `
		SELECT id::text, owner_id::text, name, shape::text,
		       ST_Y(center::geometry), ST_X(center::geometry), radius_m,
		       ST_AsGeoJSON(geom), active, metadata, created_at, updated_at
		FROM geofences
		WHERE id = $1::uuid AND owner_id = $2::uuid
	`, id, ownerID)
	g, err := scanGeofenceRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Geofence{}, false, nil
		}
		return Geofence{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Geofence{}, false, err
	}
	return g, true, nil
}

func (a *API) deleteGeofenceDB(ctx context.Context, ownerID, id string) (bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM geofences WHERE id = $1::uuid AND owner_id = $2::uuid`, id, ownerID)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

type geofenceRowScanner interface {
	Scan(dest ...any) error
}

func scanGeofenceRow(s geofenceRowScanner) (Geofence, error) {
	var (
		g        Geofence
		shape    string
		lat      *float64
		lon      *float64
		radius   *float64
		geomJSON *string
		metaRaw  []byte
	)
	if err := s.Scan(
		&g.ID,
		&g.OwnerID,
		&g.Name,
		&shape,
		&lat,
		&lon,
		&radius,
		&geomJSON,
		&g.Enabled,
		&metaRaw,
		&g.CreatedAt,
		&g.UpdatedAt,
	); err != nil {
		return Geofence{}, err
	}
	if len(metaRaw) > 0 {
		var meta struct {
			Description string   `json:"description"`
			Triggers    []string `json:"triggers"`
		}
		if err := json.Unmarshal(metaRaw, &meta); err == nil {
			g.Description = meta.Description
			g.Triggers = meta.Triggers
		}
	}
	if len(g.Triggers) == 0 {
		g.Triggers = []string{"enter", "exit"}
	}
	if lat != nil && lon != nil {
		g.Center = &LatLng{Latitude: *lat, Longitude: *lon}
	}
	g.RadiusM = radius
	if geomJSON != nil && *geomJSON != "" {
		var poly GeoPolygon
		if err := json.Unmarshal([]byte(*geomJSON), &poly); err == nil {
			g.Geometry = poly
		}
	} else if shape == "circle" && g.Center != nil && g.RadiusM != nil && *g.RadiusM > 0 {
		g.Geometry = GeoPolygon{
			Type:        "Polygon",
			Coordinates: geospatial.CircleRingCoords(g.Center.Latitude, g.Center.Longitude, *g.RadiusM, 32),
		}
	}
	return g, nil
}

func writeGeofenceDBError(w http.ResponseWriter, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23")) {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid geofence geometry or constraint"},
		})
		return
	}
	writeError(w, err)
}

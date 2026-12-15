package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/geospatial"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NamedGeofence binds a geospatial.Geofence to its human-readable name.
type NamedGeofence struct {
	Name  string
	Fence geospatial.Geofence
}

// GeofenceProvider loads active geofences for an owner.
type GeofenceProvider interface {
	ListActiveGeofences(ctx context.Context, ownerID string) ([]NamedGeofence, error)
}

// AlertRecord is a geofence transition alert to persist.
type AlertRecord struct {
	ID           string
	OwnerID      string
	DeviceID     string
	GeofenceID   string
	GeofenceName string
	Kind         string // "geofence_enter" | "geofence_exit"
	Severity     string // "info"
	Title        string
	Body         string
	CreatedAt    time.Time
}

// AlertRecorder persists emitted alerts (Postgres in production, injectable stub in tests).
type AlertRecorder interface {
	RecordAlert(ctx context.Context, alert AlertRecord) (string, error)
}

// AlertEvent is the live WebSocket alert notification published on /ws/v1/live.
type AlertEvent struct {
	Type         string `json:"type"`
	AlertID      string `json:"alert_id"`
	Kind         string `json:"kind"`
	DeviceID     string `json:"device_id"`
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name,omitempty"`
	Severity     string `json:"severity"`
	Title        string `json:"title"`
	CreatedAt    string `json:"created_at"`
	ServerTime   string `json:"server_time"`
}

type deviceFenceKey struct {
	deviceID   string
	geofenceID string
}

// fencePresence stores only boolean inside/outside state with a volatile TTL (<= 90s).
// Live coordinates are NEVER retained in gateway memory.
type fencePresence struct {
	inside    bool
	expiresAt time.Time
}

// GeofenceEvaluator tracks volatile per-(device, geofence) boolean presence, evaluates
// circle and polygon transitions via internal/geospatial, persists alerts, broadcasts
// alert.event frames to the owner's live WS clients, and increments Prometheus alert counters.
type GeofenceEvaluator struct {
	provider GeofenceProvider
	recorder AlertRecorder
	hub      *LiveHub
	metrics  *observability.Metrics
	logger   *slog.Logger
	stateTTL time.Duration

	mu        sync.Mutex
	prevState map[deviceFenceKey]fencePresence
}

// NewGeofenceEvaluator constructs a GeofenceEvaluator with volatile boolean presence (<= 90s).
func NewGeofenceEvaluator(
	provider GeofenceProvider,
	recorder AlertRecorder,
	hub *LiveHub,
	metrics *observability.Metrics,
	logger *slog.Logger,
) *GeofenceEvaluator {
	return &GeofenceEvaluator{
		provider:  provider,
		recorder:  recorder,
		hub:       hub,
		metrics:   metrics,
		logger:    logger,
		stateTTL:  privacy.LiveLocationMaxTTL,
		prevState: make(map[deviceFenceKey]fencePresence),
	}
}

func (e *GeofenceEvaluator) effectiveTTL() time.Duration {
	return privacy.ClampLiveTTL(e.stateTTL)
}

// ClearDevice removes tracked geofence state for deviceID (e.g. on revoke or stop).
func (e *GeofenceEvaluator) ClearDevice(deviceID string) {
	if e == nil || deviceID == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for k := range e.prevState {
		if k.deviceID == deviceID {
			delete(e.prevState, k)
		}
	}
}

type pendingTransition struct {
	key        deviceFenceKey
	fence      NamedGeofence
	transition geospatial.Transition
	insideNow  bool
}

// Evaluate checks all active geofences for ownerID against curr, records alerts on
// enter/exit transitions, broadcasts alert.event frames, and increments metrics.
// Callers MUST only invoke Evaluate when live_tracking consent is granted.
func (e *GeofenceEvaluator) Evaluate(ctx context.Context, ownerID, deviceID string, curr geospatial.Point) []AlertEvent {
	if e == nil || e.provider == nil || deviceID == "" {
		return nil
	}
	fences, err := e.provider.ListActiveGeofences(ctx, ownerID)
	if err != nil {
		if e.logger != nil {
			e.logger.Warn("geofence list failed", "device_id", deviceID, "error", err)
		}
		return nil
	}
	if len(fences) == 0 {
		return nil
	}

	now := time.Now().UTC()
	ttl := e.effectiveTTL()
	var transitions []pendingTransition
	e.mu.Lock()
	for k, st := range e.prevState {
		if !now.Before(st.expiresAt) {
			delete(e.prevState, k)
		}
	}
	for _, nf := range fences {
		key := deviceFenceKey{deviceID: deviceID, geofenceID: nf.Fence.ID}
		var prevPtr *bool
		if prev, seen := e.prevState[key]; seen && now.Before(prev.expiresAt) {
			v := prev.inside
			prevPtr = &v
		}
		tr, insideNow := geospatial.DetectTransitionFromState(prevPtr, nf.Fence, curr)
		if tr == geospatial.TransitionEnter || tr == geospatial.TransitionExit {
			// Defer advancing state until alert persistence succeeds so transient DB
			// errors are retried on the next fix instead of silently lost.
			transitions = append(transitions, pendingTransition{
				key:        key,
				fence:      nf,
				transition: tr,
				insideNow:  insideNow,
			})
			continue
		}
		e.prevState[key] = fencePresence{
			inside:    insideNow,
			expiresAt: now.Add(ttl),
		}
	}
	e.mu.Unlock()

	if len(transitions) == 0 {
		return nil
	}

	emitted := make([]AlertEvent, 0, len(transitions))
	for _, pt := range transitions {
		alertTime := time.Now().UTC()
		kind := "geofence_enter"
		verb := "Entered"
		if pt.transition == geospatial.TransitionExit {
			kind = "geofence_exit"
			verb = "Exited"
		}
		fenceName := strings.TrimSpace(pt.fence.Name)
		if fenceName == "" {
			fenceName = pt.fence.Fence.ID
		}
		title := fmt.Sprintf("%s geofence %s", verb, fenceName)
		body := fmt.Sprintf("Device %s %s geofence %s", deviceID, strings.ToLower(verb), fenceName)

		rec := AlertRecord{
			ID:           uuid.NewString(),
			OwnerID:      ownerID,
			DeviceID:     deviceID,
			GeofenceID:   pt.fence.Fence.ID,
			GeofenceName: fenceName,
			Kind:         kind,
			Severity:     "info",
			Title:        title,
			Body:         body,
			CreatedAt:    alertTime,
		}
		alertID := rec.ID
		if e.recorder != nil {
			storedID, err := e.recorder.RecordAlert(ctx, rec)
			if err != nil {
				if e.logger != nil {
					e.logger.Warn("geofence alert persist failed", "device_id", deviceID, "geofence_id", pt.fence.Fence.ID, "kind", kind, "error", err)
				}
				// Do not advance prevState or broadcast a non-persisted alert.event.
				continue
			}
			if storedID != "" {
				alertID = storedID
			}
		}

		e.mu.Lock()
		e.prevState[pt.key] = fencePresence{
			inside:    pt.insideNow,
			expiresAt: alertTime.Add(ttl),
		}
		e.mu.Unlock()

		ts := alertTime.Format(time.RFC3339)
		evt := AlertEvent{
			Type:         "alert.event",
			AlertID:      alertID,
			Kind:         kind,
			DeviceID:     deviceID,
			GeofenceID:   pt.fence.Fence.ID,
			GeofenceName: fenceName,
			Severity:     "info",
			Title:        title,
			CreatedAt:    ts,
			ServerTime:   ts,
		}
		emitted = append(emitted, evt)

		if e.metrics != nil {
			e.metrics.AlertsEmittedTotal.WithLabelValues(e.metrics.Service, kind).Inc()
		}
		if e.hub != nil {
			if payload, err := json.Marshal(evt); err == nil {
				e.hub.BroadcastToOwner(ownerID, deviceID, payload)
			}
		}
	}
	return emitted
}

// PostgresGeofenceProvider loads active geofences from Postgres with RLS app.current_owner_id.
type PostgresGeofenceProvider struct {
	pool *pgxpool.Pool
}

// NewPostgresGeofenceProvider constructs a Postgres-backed GeofenceProvider.
func NewPostgresGeofenceProvider(pool *pgxpool.Pool) *PostgresGeofenceProvider {
	return &PostgresGeofenceProvider{pool: pool}
}

// ListActiveGeofences fetches active circle and polygon geofences for ownerID under RLS.
func (p *PostgresGeofenceProvider) ListActiveGeofences(ctx context.Context, ownerID string) ([]NamedGeofence, error) {
	if p == nil || p.pool == nil || strings.TrimSpace(ownerID) == "" {
		return nil, nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, name, shape::text,
		       ST_Y(center::geometry), ST_X(center::geometry),
		       radius_m,
		       ST_AsGeoJSON(geom::geometry)
		FROM geofences
		WHERE owner_id = $1 AND active = TRUE
	`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []NamedGeofence
	for rows.Next() {
		var (
			id          string
			name        string
			shape       string
			centerLat   *float64
			centerLon   *float64
			radiusM     *float64
			geomGeoJSON *string
		)
		if err := rows.Scan(&id, &name, &shape, &centerLat, &centerLon, &radiusM, &geomGeoJSON); err != nil {
			return nil, err
		}
		switch shape {
		case string(geospatial.FenceCircle):
			if centerLat == nil || centerLon == nil || radiusM == nil || *radiusM <= 0 {
				continue
			}
			out = append(out, NamedGeofence{
				Name: name,
				Fence: geospatial.Geofence{
					ID:   id,
					Kind: geospatial.FenceCircle,
					Circle: &geospatial.Circle{
						Center: geospatial.Point{Lat: *centerLat, Lon: *centerLon},
						Radius: *radiusM,
					},
				},
			})
		case string(geospatial.FencePolygon):
			if geomGeoJSON == nil || strings.TrimSpace(*geomGeoJSON) == "" {
				continue
			}
			poly, err := parseGeoJSONPolygon(*geomGeoJSON)
			if err != nil {
				continue
			}
			out = append(out, NamedGeofence{
				Name: name,
				Fence: geospatial.Geofence{
					ID:      id,
					Kind:    geospatial.FencePolygon,
					Polygon: poly,
				},
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

// parseGeoJSONPolygon parses a PostGIS ST_AsGeoJSON Polygon into geospatial.Polygon.
func parseGeoJSONPolygon(raw string) (*geospatial.Polygon, error) {
	var gj struct {
		Type        string        `json:"type"`
		Coordinates [][][]float64 `json:"coordinates"`
	}
	if err := json.Unmarshal([]byte(raw), &gj); err != nil {
		return nil, err
	}
	if !strings.EqualFold(gj.Type, "Polygon") || len(gj.Coordinates) == 0 || len(gj.Coordinates[0]) < 3 {
		return nil, errors.New("invalid geojson polygon")
	}
	ring := gj.Coordinates[0]
	n := len(ring)
	if n > 3 && len(ring[0]) >= 2 && len(ring[n-1]) >= 2 &&
		ring[0][0] == ring[n-1][0] && ring[0][1] == ring[n-1][1] {
		n--
	}
	verts := make([]geospatial.Point, 0, n)
	for i := 0; i < n; i++ {
		if len(ring[i]) < 2 {
			continue
		}
		// GeoJSON coordinate order is [longitude, latitude].
		verts = append(verts, geospatial.Point{Lat: ring[i][1], Lon: ring[i][0]})
	}
	if len(verts) < 3 {
		return nil, errors.New("polygon requires at least 3 vertices")
	}
	return &geospatial.Polygon{Vertices: verts}, nil
}

// PostgresAlertRecorder persists geofence alerts into Postgres `alerts` under RLS.
type PostgresAlertRecorder struct {
	pool *pgxpool.Pool
}

// NewPostgresAlertRecorder constructs a Postgres-backed AlertRecorder.
func NewPostgresAlertRecorder(pool *pgxpool.Pool) *PostgresAlertRecorder {
	return &PostgresAlertRecorder{pool: pool}
}

// RecordAlert inserts one alert row inside an RLS-scoped transaction.
func (r *PostgresAlertRecorder) RecordAlert(ctx context.Context, alert AlertRecord) (string, error) {
	if r == nil || r.pool == nil {
		return "", errors.New("postgres alert recorder unavailable")
	}
	if strings.TrimSpace(alert.OwnerID) == "" {
		return "", errors.New("alert missing owner_id")
	}
	id := strings.TrimSpace(alert.ID)
	if id == "" {
		id = uuid.NewString()
	}
	severity := strings.TrimSpace(alert.Severity)
	if severity == "" {
		severity = "info"
	}
	createdAt := alert.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	payloadJSON, _ := json.Marshal(map[string]any{
		"geofence_id":   alert.GeofenceID,
		"geofence_name": alert.GeofenceName,
		"device_id":     alert.DeviceID,
		"kind":          alert.Kind,
	})

	var devPtr, fencePtr *string
	if _, err := uuid.Parse(alert.DeviceID); err == nil {
		d := alert.DeviceID
		devPtr = &d
	}
	if _, err := uuid.Parse(alert.GeofenceID); err == nil {
		f := alert.GeofenceID
		fencePtr = &f
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, alert.OwnerID); err != nil {
		return "", err
	}

	var insertedID string
	err = tx.QueryRow(ctx, `
		INSERT INTO alerts (
			id, owner_id, device_id, geofence_id, kind, severity, title, body, payload, created_at
		) VALUES (
			$1, $2, $3, $4, $5::alert_kind, $6::alert_severity, $7, $8, $9, $10
		)
		RETURNING id::text
	`,
		id,
		alert.OwnerID,
		devPtr,
		fencePtr,
		alert.Kind,
		severity,
		alert.Title,
		alert.Body,
		payloadJSON,
		createdAt.UTC(),
	).Scan(&insertedID)
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return insertedID, nil
}

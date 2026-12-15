package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListAlerts returns owner alerts (OpenAPI: { "alerts": [...] }).
func (a *API) ListAlerts(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	includeDismissed, _ := strconv.ParseBool(r.URL.Query().Get("include_dismissed"))
	if a.DB != nil {
		list, err := a.listAlertsDB(r.Context(), sess.OwnerID, includeDismissed)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
		return
	}
	list := a.resources().ListAlerts(sess.OwnerID, includeDismissed)
	writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
}

// GetAlert returns one alert.
func (a *API) GetAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	var (
		al Alert
		ok bool
	)
	if a.DB != nil {
		al, ok, err = a.getAlertDB(r.Context(), sess.OwnerID, id)
		if err != nil {
			writeError(w, err)
			return
		}
	} else {
		al, ok = a.resources().GetAlert(sess.OwnerID, id)
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

// AckAlert acknowledges an alert.
func (a *API) AckAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	now := time.Now().UTC()

	var (
		al Alert
		ok bool
	)
	if a.DB != nil {
		al, ok, err = a.ackAlertDB(r.Context(), sess.OwnerID, id, now)
		if err != nil {
			writeError(w, err)
			return
		}
	} else {
		al, ok = a.resources().UpdateAlert(sess.OwnerID, id, func(item *Alert) {
			if item.AckedAt == nil {
				item.AckedAt = &now
			}
		})
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

// DismissAlert dismisses an alert (keeps record with dismissed_at).
func (a *API) DismissAlert(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	now := time.Now().UTC()

	var (
		al Alert
		ok bool
	)
	if a.DB != nil {
		al, ok, err = a.dismissAlertDB(r.Context(), sess.OwnerID, id, now)
		if err != nil {
			writeError(w, err)
			return
		}
	} else {
		al, ok = a.resources().UpdateAlert(sess.OwnerID, id, func(item *Alert) {
			item.DismissedAt = &now
			if item.AckedAt == nil {
				item.AckedAt = &now
			}
		})
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "alert not found"},
		})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

func scanAlertRow(s rowScanner) (Alert, error) {
	var (
		al         Alert
		deviceID   *string
		geofenceID *string
		payloadRaw []byte
	)
	if err := s.Scan(
		&al.ID,
		&al.OwnerID,
		&deviceID,
		&geofenceID,
		&al.Kind,
		&al.Severity,
		&al.Title,
		&al.Body,
		&payloadRaw,
		&al.AckedAt,
		&al.CreatedAt,
	); err != nil {
		return Alert{}, err
	}
	if deviceID != nil {
		al.DeviceID = *deviceID
	}
	if geofenceID != nil {
		al.GeofenceID = *geofenceID
	}
	al.CreatedAt = al.CreatedAt.UTC()
	if al.AckedAt != nil {
		u := al.AckedAt.UTC()
		al.AckedAt = &u
	}
	if len(payloadRaw) > 0 {
		var payload map[string]any
		if err := json.Unmarshal(payloadRaw, &payload); err == nil && len(payload) > 0 {
			al.Payload = payload
			if rawDismissed, ok := payload["dismissed_at"].(string); ok && rawDismissed != "" {
				if t, err := time.Parse(time.RFC3339Nano, rawDismissed); err == nil {
					u := t.UTC()
					al.DismissedAt = &u
				} else if t, err := time.Parse(time.RFC3339, rawDismissed); err == nil {
					u := t.UTC()
					al.DismissedAt = &u
				}
			}
		}
	}
	return al, nil
}

func (a *API) listAlertsDB(ctx context.Context, ownerID string, includeDismissed bool) ([]Alert, error) {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT id::text, owner_id::text, device_id::text, geofence_id::text,
		       kind::text, severity::text, title, COALESCE(body, ''),
		       payload, acknowledged_at, created_at
		FROM alerts
		WHERE owner_id = $1::uuid
		  AND ($2::bool OR payload->>'dismissed_at' IS NULL)
		ORDER BY created_at DESC
	`, ownerID, includeDismissed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Alert, 0)
	for rows.Next() {
		al, err := scanAlertRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, al)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *API) getAlertDB(ctx context.Context, ownerID, id string) (Alert, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Alert{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Alert{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Alert{}, false, err
	}
	row := tx.QueryRow(ctx, `
		SELECT id::text, owner_id::text, device_id::text, geofence_id::text,
		       kind::text, severity::text, title, COALESCE(body, ''),
		       payload, acknowledged_at, created_at
		FROM alerts
		WHERE id = $1::uuid AND owner_id = $2::uuid
	`, id, ownerID)
	al, err := scanAlertRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Alert{}, false, nil
		}
		return Alert{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, false, err
	}
	return al, true, nil
}

func (a *API) ackAlertDB(ctx context.Context, ownerID, id string, now time.Time) (Alert, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Alert{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Alert{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Alert{}, false, err
	}
	row := tx.QueryRow(ctx, `
		UPDATE alerts
		SET acknowledged_at = COALESCE(acknowledged_at, $3)
		WHERE id = $1::uuid AND owner_id = $2::uuid
		RETURNING id::text, owner_id::text, device_id::text, geofence_id::text,
		          kind::text, severity::text, title, COALESCE(body, ''),
		          payload, acknowledged_at, created_at
	`, id, ownerID, now)
	al, err := scanAlertRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Alert{}, false, nil
		}
		return Alert{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, false, err
	}
	return al, true, nil
}

func (a *API) dismissAlertDB(ctx context.Context, ownerID, id string, now time.Time) (Alert, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return Alert{}, false, nil
	}
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return Alert{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return Alert{}, false, err
	}
	dismissedStr := now.UTC().Format(time.RFC3339Nano)
	row := tx.QueryRow(ctx, `
		UPDATE alerts
		SET acknowledged_at = COALESCE(acknowledged_at, $3),
		    payload = jsonb_set(COALESCE(payload, '{}'::jsonb), '{dismissed_at}', to_jsonb($4::text), true)
		WHERE id = $1::uuid AND owner_id = $2::uuid
		RETURNING id::text, owner_id::text, device_id::text, geofence_id::text,
		          kind::text, severity::text, title, COALESCE(body, ''),
		          payload, acknowledged_at, created_at
	`, id, ownerID, now, dismissedStr)
	al, err := scanAlertRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Alert{}, false, nil
		}
		return Alert{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Alert{}, false, err
	}
	return al, true, nil
}

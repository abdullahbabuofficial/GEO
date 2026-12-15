package handlers

import (
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// --- Geofences ---

type geofence struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	RadiusM     *float64  `json:"radiusM,omitempty"`
	Triggers    []string  `json:"triggers"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

var (
	geoMu sync.Mutex
	geos  = map[string]geofence{}
)

func (a *API) ListGeofences(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	geoMu.Lock()
	defer geoMu.Unlock()
	list := make([]geofence, 0, len(geos))
	for _, g := range geos {
		list = append(list, g)
	}
	writeJSON(w, http.StatusOK, map[string]any{"geofences": list})
}

func (a *API) CreateGeofence(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		RadiusM     *float64 `json:"radiusM"`
		Triggers    []string `json:"triggers"`
	}
	_ = decodeJSON(r, &body)
	if body.Name == "" {
		body.Name = "Place"
	}
	if len(body.Triggers) == 0 {
		body.Triggers = []string{"enter", "exit"}
	}
	g := geofence{
		ID:          uuid.NewString(),
		Name:        body.Name,
		Description: body.Description,
		RadiusM:     body.RadiusM,
		Triggers:    body.Triggers,
		Enabled:     true,
		CreatedAt:   time.Now().UTC(),
	}
	geoMu.Lock()
	geos[g.ID] = g
	geoMu.Unlock()
	writeJSON(w, http.StatusCreated, g)
}

func (a *API) GetGeofence(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	geoMu.Lock()
	g, ok := geos[id]
	geoMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (a *API) DeleteGeofence(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	geoMu.Lock()
	delete(geos, id)
	geoMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Trips ---

type trip struct {
	ID        string     `json:"id"`
	DeviceID  string     `json:"deviceId"`
	Status    string     `json:"status"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

var (
	tripMu sync.Mutex
	trips  = map[string]trip{}
)

func (a *API) ListTrips(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	tripMu.Lock()
	defer tripMu.Unlock()
	list := make([]trip, 0, len(trips))
	for _, t := range trips {
		list = append(list, t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"trips": list})
}

func (a *API) GetTrip(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	tripMu.Lock()
	t, ok := trips[id]
	tripMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *API) DeleteTrip(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	tripMu.Lock()
	delete(trips, id)
	tripMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Alerts ---

type alert struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Severity  string    `json:"severity"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

var (
	alertMu sync.Mutex
	alerts  = map[string]alert{}
)

func (a *API) ListAlerts(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	alertMu.Lock()
	defer alertMu.Unlock()
	list := make([]alert, 0, len(alerts))
	for _, item := range alerts {
		list = append(list, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": list})
}

func (a *API) AckAlert(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	alertMu.Lock()
	al, ok := alerts[id]
	alertMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

// --- Consents ---

type consent struct {
	Purpose   string    `json:"purpose"`
	Granted   bool      `json:"granted"`
	Version   string    `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

var (
	consentMu sync.Mutex
	consents  = map[string]consent{}
)

func (a *API) ListConsents(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	consentMu.Lock()
	defer consentMu.Unlock()
	list := make([]consent, 0, len(consents))
	for _, c := range consents {
		list = append(list, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"consents": list})
}

func (a *API) UpsertConsent(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	var body consent
	if err := decodeJSON(r, &body); err != nil || body.Purpose == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if body.Version == "" {
		body.Version = "1"
	}
	body.UpdatedAt = time.Now().UTC()
	consentMu.Lock()
	consents[body.Purpose] = body
	consentMu.Unlock()
	writeJSON(w, http.StatusOK, body)
}

// --- Admin stubs ---

func (a *API) AdminHealth(w http.ResponseWriter, r *http.Request) {
	db := "skipped"
	if a.DB != nil {
		db = "ok"
		if err := a.DB.Ping(r.Context()); err != nil {
			db = "error"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"coreApi":        "ok",
		"ingestGateway":  "unknown",
		"camaraBridge":   "unknown",
		"postgres":       db,
		"redis":          "unknown",
	})
}

func (a *API) AdminCarriers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":  "simulator",
		"label": "Simulated",
	})
}

func (a *API) AdminAudit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": []any{}})
}

func (a *API) AdminConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"liveLocationTTLSeconds": 90,
		"tripRetentionDays":      7,
	})
}

func (a *API) AdminSubscriptions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": []any{}})
}

func (a *API) AdminEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": []any{}})
}

func (a *API) AdminMetrics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ingestRate": 0, "wsClients": 0})
}

func (a *API) AdminBackups(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"backups": []any{}})
}

func (a *API) GetAlert(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	alertMu.Lock()
	al, ok := alerts[id]
	alertMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, al)
}

func (a *API) DismissAlert(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	alertMu.Lock()
	defer alertMu.Unlock()
	if _, ok := alerts[id]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	delete(alerts, id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "dismissed"})
}

func (a *API) GetConsent(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	purpose := chi.URLParam(r, "purpose")
	consentMu.Lock()
	c, ok := consents[purpose]
	consentMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) TripPoints(w http.ResponseWriter, r *http.Request) {
	if _, err := requireSession(r); err != nil {
		writeError(w, err)
		return
	}
	id := chi.URLParam(r, "id")
	tripMu.Lock()
	_, ok := trips[id]
	tripMu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": []any{}})
}

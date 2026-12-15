package handlers

import (
	"sync"
	"time"
)

// ResourceStore is the in-memory backing store for geofences, trips, alerts, consents, and subscriptions.
// Used only when API.DB is nil (unit tests / in-memory dev mode).
type ResourceStore struct {
	mu       sync.RWMutex
	geos     map[string]Geofence
	trips    map[string]Trip
	alerts   map[string]Alert
	consents map[string]Consent // key: ownerID + ":" + purpose
	subs     map[string]CamaraSubscription
}

// NewResourceStore creates an empty in-memory resource store.
func NewResourceStore() *ResourceStore {
	return &ResourceStore{
		geos:     map[string]Geofence{},
		trips:    map[string]Trip{},
		alerts:   map[string]Alert{},
		consents: map[string]Consent{},
		subs:     map[string]CamaraSubscription{},
	}
}

func consentKey(ownerID, purpose string) string {
	return ownerID + ":" + purpose
}

// --- Geofences ---

func (s *ResourceStore) ListGeofences(ownerID string) []Geofence {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Geofence, 0, len(s.geos))
	for _, g := range s.geos {
		if g.OwnerID == ownerID {
			out = append(out, g)
		}
	}
	return out
}

func (s *ResourceStore) GetGeofence(ownerID, id string) (Geofence, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.geos[id]
	if !ok || g.OwnerID != ownerID {
		return Geofence{}, false
	}
	return g, true
}

func (s *ResourceStore) PutGeofence(g Geofence) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.geos[g.ID] = g
}

func (s *ResourceStore) DeleteGeofence(ownerID, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.geos[id]
	if !ok || g.OwnerID != ownerID {
		return false
	}
	delete(s.geos, id)
	return true
}

// --- Trips ---

func (s *ResourceStore) ListTrips(ownerID, deviceID string) []Trip {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Trip, 0, len(s.trips))
	for _, t := range s.trips {
		if t.OwnerID != ownerID {
			continue
		}
		if deviceID != "" && t.DeviceID != deviceID {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (s *ResourceStore) GetTrip(ownerID, id string) (Trip, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.trips[id]
	if !ok || t.OwnerID != ownerID {
		return Trip{}, false
	}
	return t, true
}

func (s *ResourceStore) PutTrip(t Trip) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trips[t.ID] = t
}

func (s *ResourceStore) DeleteTrip(ownerID, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.trips[id]
	if !ok || t.OwnerID != ownerID {
		return false
	}
	delete(s.trips, id)
	return true
}

// --- Alerts ---

func (s *ResourceStore) ListAlerts(ownerID string, includeDismissed bool) []Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Alert, 0, len(s.alerts))
	for _, a := range s.alerts {
		if a.OwnerID != ownerID {
			continue
		}
		if !includeDismissed && a.DismissedAt != nil {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (s *ResourceStore) GetAlert(ownerID, id string) (Alert, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.alerts[id]
	if !ok || a.OwnerID != ownerID {
		return Alert{}, false
	}
	return a, true
}

func (s *ResourceStore) PutAlert(a Alert) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerts[a.ID] = a
}

func (s *ResourceStore) UpdateAlert(ownerID, id string, fn func(*Alert)) (Alert, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.alerts[id]
	if !ok || a.OwnerID != ownerID {
		return Alert{}, false
	}
	fn(&a)
	s.alerts[id] = a
	return a, true
}

// --- Consents ---

func (s *ResourceStore) ListConsents(ownerID string) []Consent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Consent, 0)
	for k, c := range s.consents {
		if len(k) > len(ownerID)+1 && k[:len(ownerID)+1] == ownerID+":" {
			out = append(out, c)
		}
	}
	return out
}

func (s *ResourceStore) GetConsent(ownerID, purpose string) (Consent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.consents[consentKey(ownerID, purpose)]
	return c, ok
}

func (s *ResourceStore) PutConsent(ownerID string, c Consent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.consents[consentKey(ownerID, c.Purpose)] = c
}

func (s *ResourceStore) DeleteConsent(ownerID, purpose string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := consentKey(ownerID, purpose)
	if _, ok := s.consents[k]; !ok {
		return false
	}
	delete(s.consents, k)
	return true
}

// SeedAlert inserts an alert for tests / local demos.
func (s *ResourceStore) SeedAlert(a Alert) {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	s.PutAlert(a)
}

// --- CAMARA Subscriptions ---

func (s *ResourceStore) ListSubscriptions(ownerID string) []CamaraSubscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CamaraSubscription, 0, len(s.subs))
	for _, sub := range s.subs {
		if sub.OwnerID == ownerID && sub.Status != "deleted" {
			out = append(out, sub)
		}
	}
	// Deterministic newest-first ordering matching Postgres ORDER BY created_at DESC.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CreatedAt.After(out[j-1].CreatedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func (s *ResourceStore) PutSubscription(sub CamaraSubscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subs == nil {
		s.subs = map[string]CamaraSubscription{}
	}
	s.subs[sub.ID] = sub
}

func (s *ResourceStore) GetSubscription(ownerID, id string) (CamaraSubscription, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.subs[id]
	if !ok || sub.OwnerID != ownerID || sub.Status == "deleted" {
		return CamaraSubscription{}, false
	}
	return sub, true
}

func (s *ResourceStore) DeleteSubscription(ownerID, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[id]
	if !ok || sub.OwnerID != ownerID || sub.Status == "deleted" {
		return false
	}
	delete(s.subs, id)
	return true
}

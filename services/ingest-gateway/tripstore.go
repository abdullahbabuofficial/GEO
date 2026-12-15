package main

import (
	"context"
	"sync"
	"time"
)

// TripPoint is a durable recorded sample. Live-only points must never use this path.
type TripPoint struct {
	DeviceID   string    `json:"device_id"`
	TripID     string    `json:"trip_id"`
	Lat        float64   `json:"lat"`
	Lon        float64   `json:"lon"`
	AccuracyM  *float64  `json:"accuracy_m,omitempty"`
	ObservedAt time.Time `json:"observed_at"`
	ReceivedAt time.Time `json:"received_at"`
}

// TripStore is the durable persistence interface for recorded trips.
// Production will write to Postgres/Timescale; tests use the in-memory impl.
type TripStore interface {
	AppendPoint(ctx context.Context, point TripPoint) error
	Points(tripID string) []TripPoint
}

// MemoryTripStore is an in-memory TripStore for tests and local scaffolds.
type MemoryTripStore struct {
	mu   sync.Mutex
	data map[string][]TripPoint
}

// NewMemoryTripStore constructs an empty durable trip store.
func NewMemoryTripStore() *MemoryTripStore {
	return &MemoryTripStore{data: make(map[string][]TripPoint)}
}

func (s *MemoryTripStore) AppendPoint(_ context.Context, point TripPoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[point.TripID] = append(s.data[point.TripID], point)
	return nil
}

func (s *MemoryTripStore) Points(tripID string) []TripPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.data[tripID]
	out := make([]TripPoint, len(src))
	copy(out, src)
	return out
}

// RecordingRegistry tracks which devices currently have trip recording active.
type RecordingRegistry struct {
	mu    sync.RWMutex
	trips map[string]string // deviceID -> tripID
}

// NewRecordingRegistry returns an empty registry.
func NewRecordingRegistry() *RecordingRegistry {
	return &RecordingRegistry{trips: make(map[string]string)}
}

// Start marks deviceID as recording under tripID.
func (r *RecordingRegistry) Start(deviceID, tripID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.trips[deviceID] = tripID
}

// Stop clears recording for deviceID.
func (r *RecordingRegistry) Stop(deviceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.trips, deviceID)
}

// ActiveTrip returns the trip id when recording is active.
func (r *RecordingRegistry) ActiveTrip(deviceID string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.trips[deviceID]
	return id, ok
}

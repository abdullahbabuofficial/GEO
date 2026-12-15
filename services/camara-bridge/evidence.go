package main

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// NetworkEvidence is carrier-derived confidence input forwarded to the
// ConfidenceEvidence sink. Callers must not log raw coordinates or MSISDN.
type NetworkEvidence struct {
	EventID      string
	EvidenceType string // location_verification | geofence_enter | geofence_exit | sim_swap
	Mode         string // simulated | provider (maps from simulator/provider)
	DeviceRef    string // opaque reference — never log as phone
	Subscription string
	ObservedAt   time.Time
	Attributes   map[string]string // non-PII attributes only (e.g. verificationResult)
}

// ConfidenceEvidenceSink receives network evidence for the confidence engine.
type ConfidenceEvidenceSink interface {
	IngestNetworkEvidence(ctx context.Context, ev NetworkEvidence) error
}

// MemoryEvidenceSink is a development sink that keeps recent evidence in memory.
type MemoryEvidenceSink struct {
	log *slog.Logger
	mu  sync.Mutex
	all []NetworkEvidence
}

func NewMemoryEvidenceSink(log *slog.Logger) *MemoryEvidenceSink {
	return &MemoryEvidenceSink{log: log}
}

func (s *MemoryEvidenceSink) IngestNetworkEvidence(ctx context.Context, ev NetworkEvidence) error {
	_ = ctx
	s.mu.Lock()
	s.all = append(s.all, ev)
	if len(s.all) > 1000 {
		s.all = s.all[len(s.all)-1000:]
	}
	n := len(s.all)
	s.mu.Unlock()
	s.log.Info("network evidence ingested",
		"event_id", ev.EventID,
		"evidence_type", ev.EvidenceType,
		"mode", ev.Mode,
		"buffered", n,
	)
	return nil
}

func (s *MemoryEvidenceSink) Snapshot() []NetworkEvidence {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]NetworkEvidence, len(s.all))
	copy(out, s.all)
	return out
}

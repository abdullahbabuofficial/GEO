package auth

import (
	"sync"
	"time"
)

// slidingGate is a process-local sliding-window counter.
type slidingGate struct {
	mu     sync.Mutex
	window time.Duration
	max    int
	hits   []time.Time
}

func (g *slidingGate) allow(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := now.Add(-g.window)
	kept := g.hits[:0]
	for _, h := range g.hits {
		if h.After(cutoff) {
			kept = append(kept, h)
		}
	}
	g.hits = kept
	if len(g.hits) >= g.max {
		return false
	}
	g.hits = append(g.hits, now)
	return true
}

func (s *Service) allowRecoveryAttempt(now time.Time) bool {
	s.recoveryOnce.Do(func() {
		maxN := s.RecoveryMax
		if maxN <= 0 {
			maxN = 5
		}
		window := s.RecoveryWindow
		if window <= 0 {
			window = time.Minute
		}
		s.recoveryGate = &slidingGate{max: maxN, window: window}
	})
	return s.recoveryGate.allow(now)
}

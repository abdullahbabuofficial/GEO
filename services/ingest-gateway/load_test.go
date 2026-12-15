package main

import (
	"context"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestIngestLoad reports p50/p95/p99 for in-process ingest.
// It stays out of the default suite unless GEO_LOAD=1.
func TestIngestLoad(t *testing.T) {
	if os.Getenv("GEO_LOAD") != "1" {
		t.Skip("set GEO_LOAD=1 to run the ingest load test")
	}
	g := testGateway(t)
	ctx := context.Background()
	workers := 4
	duration := 8 * time.Second
	var ops atomic.Int64
	var errs atomic.Int64
	var mu sync.Mutex
	samples := make([]time.Duration, 0, 100000)

	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			local := make([]time.Duration, 0, 4096)
			i := 0
			for time.Since(start) < duration {
				msg := TelemetryMessage{
					Type:     "location",
					DeviceID: "dev-1",
					Lat:      f64(51.5),
					Lon:      f64(-0.12),
					Seq:      i64(int64(id*1_000_000 + i)),
				}
				t0 := time.Now()
				ack := g.HandleTelemetry(ctx, msg)
				local = append(local, time.Since(t0))
				ops.Add(1)
				if !ack.OK {
					errs.Add(1)
				}
				i++
			}
			mu.Lock()
			samples = append(samples, local...)
			mu.Unlock()
		}(w)
	}
	wg.Wait()
	if len(samples) == 0 {
		t.Fatal("no samples")
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	pct := func(p float64) time.Duration {
		idx := int(float64(len(samples)-1) * p)
		return samples[idx]
	}
	t.Logf("ops=%d errors=%d p50=%s p95=%s p99=%s",
		ops.Load(), errs.Load(), pct(0.50), pct(0.95), pct(0.99))
	if errs.Load() != 0 {
		t.Fatalf("ingest errors: %d", errs.Load())
	}
}

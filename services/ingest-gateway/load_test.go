package main

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestIngestLoadSoak measures in-process ingest throughput and latency.
// Run with GEO_LOAD=1. It is not part of the default unit suite.
func TestIngestLoadSoak(t *testing.T) {
	if os.Getenv("GEO_LOAD") != "1" {
		t.Skip("set GEO_LOAD=1 to run the ingest soak")
	}
	g := testGateway(t)
	ctx := context.Background()
	workers := 4
	duration := 15 * time.Second
	var ops atomic.Int64
	var errs atomic.Int64
	var mu sync.Mutex
	samples := make([]time.Duration, 0, 200000)

	var memBefore runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memBefore)

	start := time.Now()
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]time.Duration, 0, 8192)
			for time.Since(start) < duration {
				t0 := time.Now()
				ack := g.HandleTelemetry(ctx, TelemetryMessage{
					Type: "location", DeviceID: "dev-1", Lat: 51.5, Lon: -0.12,
				})
				dt := time.Since(t0)
				local = append(local, dt)
				ops.Add(1)
				if !ack.OK {
					errs.Add(1)
				}
			}
			mu.Lock()
			samples = append(samples, local...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	runtime.GC()
	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)

	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	pct := func(p float64) time.Duration {
		if len(samples) == 0 {
			return 0
		}
		i := int(float64(len(samples)-1) * p)
		return samples[i]
	}
	n := ops.Load()
	e := errs.Load()
	report := map[string]any{
		"ops":            n,
		"errors":         e,
		"error_rate":     float64(e) / float64(n),
		"elapsed_s":      elapsed.Seconds(),
		"throughput_ops": float64(n) / elapsed.Seconds(),
		"p50_us":         pct(0.50).Microseconds(),
		"p95_us":         pct(0.95).Microseconds(),
		"p99_us":         pct(0.99).Microseconds(),
		"heap_before":    memBefore.HeapAlloc,
		"heap_after":     memAfter.HeapAlloc,
		"heap_delta":     int64(memAfter.HeapAlloc) - int64(memBefore.HeapAlloc),
	}
	raw, _ := json.Marshal(report)
	t.Log(string(raw))
	if e != 0 {
		t.Fatalf("error rate %d/%d", e, n)
	}
}

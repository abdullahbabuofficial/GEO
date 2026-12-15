package middleware_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/stretchr/testify/require"
)

func withOwner(req *http.Request, ownerID string) *http.Request {
	sess := &auth.Session{
		ID:        "sess-" + ownerID,
		OwnerID:   ownerID,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	return req.WithContext(context.WithValue(req.Context(), middleware.SessionKey, sess))
}

func TestIdempotencyReplayAndConflict(t *testing.T) {
	var calls atomic.Int32
	h := middleware.Idempotency(nil, 24*time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"call": n,
			"echo": string(body),
		})
	}))

	// First request executes downstream handler.
	req1 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Home"}`)), "owner-1")
	req1.Header.Set("Idempotency-Key", "idem-key-0001")
	rr1 := httptest.NewRecorder()
	h.ServeHTTP(rr1, req1)
	require.Equal(t, http.StatusCreated, rr1.Code)
	require.Empty(t, rr1.Header().Get("X-Idempotency-Replayed"))
	require.Equal(t, int32(1), calls.Load())

	// Second request with identical payload replays cached response with X-Idempotency-Replayed: true.
	req2 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Home"}`)), "owner-1")
	req2.Header.Set("Idempotency-Key", "idem-key-0001")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	require.Equal(t, http.StatusCreated, rr2.Code)
	require.Equal(t, "true", rr2.Header().Get("X-Idempotency-Replayed"))
	require.Equal(t, "application/json", rr2.Header().Get("Content-Type"))
	require.Equal(t, rr1.Body.String(), rr2.Body.String())
	require.Equal(t, int32(1), calls.Load(), "replayed request must not re-execute handler")

	// Third request reusing same key with different payload returns 409 idempotency_conflict.
	req3 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Work"}`)), "owner-1")
	req3.Header.Set("Idempotency-Key", "idem-key-0001")
	rr3 := httptest.NewRecorder()
	h.ServeHTTP(rr3, req3)
	require.Equal(t, http.StatusConflict, rr3.Code)
	require.Contains(t, rr3.Body.String(), "idempotency_conflict")
	require.Equal(t, int32(1), calls.Load())
}

func TestIdempotencyDoesNotCache5xxOrNoStore(t *testing.T) {
	t.Run("5xx_not_cached", func(t *testing.T) {
		var calls atomic.Int32
		h := middleware.Idempotency(nil, time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"error":"temporary"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))

		req1 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(`{"device_id":"d1"}`)), "owner-1")
		req1.Header.Set("Idempotency-Key", "retry-after-500")
		rr1 := httptest.NewRecorder()
		h.ServeHTTP(rr1, req1)
		require.Equal(t, http.StatusInternalServerError, rr1.Code)

		req2 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(`{"device_id":"d1"}`)), "owner-1")
		req2.Header.Set("Idempotency-Key", "retry-after-500")
		rr2 := httptest.NewRecorder()
		h.ServeHTTP(rr2, req2)
		require.Equal(t, http.StatusCreated, rr2.Code)
		require.Empty(t, rr2.Header().Get("X-Idempotency-Replayed"))
		require.Equal(t, int32(2), calls.Load())

		// Subsequent retry after 201 IS cached and replayed.
		req3 := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(`{"device_id":"d1"}`)), "owner-1")
		req3.Header.Set("Idempotency-Key", "retry-after-500")
		rr3 := httptest.NewRecorder()
		h.ServeHTTP(rr3, req3)
		require.Equal(t, http.StatusCreated, rr3.Code)
		require.Equal(t, "true", rr3.Header().Get("X-Idempotency-Replayed"))
		require.Equal(t, int32(2), calls.Load())
	})

	t.Run("no_store_not_cached", func(t *testing.T) {
		var calls atomic.Int32
		h := middleware.Idempotency(nil, time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]any{"call": n})
		}))

		for i := 1; i <= 2; i++ {
			req := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/sessions/start", strings.NewReader(`{"device_id":"d1"}`)), "owner-1")
			req.Header.Set("Idempotency-Key", "no-store-key")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			require.Equal(t, http.StatusOK, rr.Code)
			require.Empty(t, rr.Header().Get("X-Idempotency-Replayed"))
		}
		require.Equal(t, int32(2), calls.Load())
	})
}

func TestIdempotencyOwnerIsolation(t *testing.T) {
	var calls atomic.Int32
	h := middleware.Idempotency(nil, time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		sess := middleware.SessionFrom(r.Context())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"owner": sess.OwnerID,
			"call":  n,
		})
	}))

	reqA := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Shared"}`)), "owner-A")
	reqA.Header.Set("Idempotency-Key", "same-key")
	rrA := httptest.NewRecorder()
	h.ServeHTTP(rrA, reqA)
	require.Equal(t, http.StatusCreated, rrA.Code)
	require.Contains(t, rrA.Body.String(), `"owner":"owner-A"`)

	// Different owner with same key and different payload must NOT conflict or see owner-A's cached body.
	reqB := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Different"}`)), "owner-B")
	reqB.Header.Set("Idempotency-Key", "same-key")
	rrB := httptest.NewRecorder()
	h.ServeHTTP(rrB, reqB)
	require.Equal(t, http.StatusCreated, rrB.Code)
	require.Empty(t, rrB.Header().Get("X-Idempotency-Replayed"))
	require.Contains(t, rrB.Body.String(), `"owner":"owner-B"`)
	require.Equal(t, int32(2), calls.Load())
}

func TestIdempotencyKeyValidationAndBodyCap(t *testing.T) {
	h := middleware.Idempotency(nil, time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	t.Run("rejects_overlong_and_control_char_keys", func(t *testing.T) {
		badKeys := []string{
			strings.Repeat("x", 129),
			"bad\r\nkey",
			"bad\nkey",
			"bad\x00key",
			"   ",
		}
		for _, k := range badKeys {
			req := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{}`)), "owner-1")
			req.Header.Set("Idempotency-Key", k)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			require.Equal(t, http.StatusBadRequest, rr.Code, "expected 400 for key %q", k)
			require.Contains(t, rr.Body.String(), "validation_error")
		}
	})

	t.Run("rejects_body_exceeding_1MiB", func(t *testing.T) {
		oversized := `{"pad":"` + strings.Repeat("A", (1<<20)+64) + `"}`
		req := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(oversized)), "owner-1")
		req.Header.Set("Idempotency-Key", "valid-key-for-oversized")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusRequestEntityTooLarge, rr.Code)
		require.Contains(t, rr.Body.String(), "payload_too_large")
	})
}

func TestIdempotencyConcurrentDuplicatesExecuteOnce(t *testing.T) {
	var calls atomic.Int32
	h := middleware.Idempotency(nil, time.Hour)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(25 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"only-one"}`))
	}))

	const workers = 6
	var wg sync.WaitGroup
	wg.Add(workers)
	codes := make([]int, workers)
	replayedCount := atomic.Int32{}
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			req := withOwner(httptest.NewRequest(http.MethodPost, "/api/v1/geofences", strings.NewReader(`{"name":"Race"}`)), "owner-race")
			req.Header.Set("Idempotency-Key", "concurrent-key-1")
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			codes[i] = rr.Code
			if rr.Header().Get("X-Idempotency-Replayed") == "true" {
				replayedCount.Add(1)
			}
		}()
	}
	wg.Wait()

	for _, c := range codes {
		require.Equal(t, http.StatusCreated, c)
	}
	require.Equal(t, int32(1), calls.Load(), "concurrent identical requests must execute downstream only once")
	require.Equal(t, int32(workers-1), replayedCount.Load())
}

package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/redis/go-redis/v9"
)

const (
	defaultIdempotencyTTL       = 24 * time.Hour
	maxIdempotencyKeyLen        = 128
	maxIdempotencyBodyBytes     = 1 << 20 // 1 MiB
	maxIdempotencyMemEntries    = 4096
	idempotencyRedisKeyPrefix   = "idem:v1:"
	idempotencyReplayedHeader   = "X-Idempotency-Replayed"
	idempotencyKeyHeader        = "Idempotency-Key"
	idempotencyRedisOpTimeout   = 2 * time.Second
	idempotencyInFlightTTL      = 30 * time.Second
	idempotencyWaitPollInterval = 25 * time.Millisecond
	idempotencyWaitMaxDuration  = 2 * time.Second
)

type idempotencyRecord struct {
	InProgress  bool      `json:"in_progress,omitempty"`
	BodyHash    string    `json:"body_hash"`
	StatusCode  int       `json:"status_code,omitempty"`
	ContentType string    `json:"content_type,omitempty"`
	Body        []byte    `json:"body,omitempty"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type idempotencyStore struct {
	rdb        *redis.Client
	ttl        time.Duration
	maxEntries int
	now        func() time.Time

	mu      sync.Mutex
	entries map[string]idempotencyRecord

	keyLockMu sync.Mutex
	keyLocks  map[string]*refKeyLock
}

type refKeyLock struct {
	mu   sync.Mutex
	refs int
}

func newIdempotencyStore(rdb *redis.Client, ttl time.Duration) *idempotencyStore {
	if ttl <= 0 {
		ttl = defaultIdempotencyTTL
	}
	return &idempotencyStore{
		rdb:        rdb,
		ttl:        ttl,
		maxEntries: maxIdempotencyMemEntries,
		now:        func() time.Time { return time.Now().UTC() },
		entries:    make(map[string]idempotencyRecord),
		keyLocks:   make(map[string]*refKeyLock),
	}
}

func (s *idempotencyStore) lockKey(key string) func() {
	s.keyLockMu.Lock()
	kl, ok := s.keyLocks[key]
	if !ok {
		kl = &refKeyLock{}
		s.keyLocks[key] = kl
	}
	kl.refs++
	s.keyLockMu.Unlock()

	kl.mu.Lock()
	return func() {
		kl.mu.Unlock()
		s.keyLockMu.Lock()
		kl.refs--
		if kl.refs == 0 {
			delete(s.keyLocks, key)
		}
		s.keyLockMu.Unlock()
	}
}

func (s *idempotencyStore) get(ctx context.Context, key string) (idempotencyRecord, bool) {
	now := s.now()
	if s.rdb != nil {
		rctx, cancel := context.WithTimeout(ctx, idempotencyRedisOpTimeout)
		raw, err := s.rdb.Get(rctx, key).Bytes()
		cancel()
		if err == nil {
			var rec idempotencyRecord
			if jsonErr := json.Unmarshal(raw, &rec); jsonErr == nil {
				if rec.ExpiresAt.IsZero() || now.Before(rec.ExpiresAt) {
					return rec, true
				}
			}
			return idempotencyRecord{}, false
		}
		if errors.Is(err, redis.Nil) {
			return idempotencyRecord{}, false
		}
		// Redis unavailable: fall through to bounded in-memory cache.
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.entries[key]
	if !ok {
		return idempotencyRecord{}, false
	}
	if !rec.ExpiresAt.IsZero() && !now.Before(rec.ExpiresAt) {
		delete(s.entries, key)
		return idempotencyRecord{}, false
	}
	return rec, true
}

// claim atomically reserves key across instances via Redis SetNX (or in-memory fallback).
// Returns (true, zero) when this caller owns execution, or (false, existing) when another
// request already claimed or completed the key.
func (s *idempotencyStore) claim(ctx context.Context, key, bodyHash string) (bool, idempotencyRecord) {
	now := s.now()
	placeholder := idempotencyRecord{
		InProgress: true,
		BodyHash:   bodyHash,
		ExpiresAt:  now.Add(idempotencyInFlightTTL),
	}
	if s.rdb != nil {
		if encoded, err := json.Marshal(placeholder); err == nil {
			rctx, cancel := context.WithTimeout(ctx, idempotencyRedisOpTimeout)
			claimed, setErr := s.rdb.SetNX(rctx, key, encoded, idempotencyInFlightTTL).Result()
			cancel()
			if setErr == nil {
				if claimed {
					return true, idempotencyRecord{}
				}
				if existing, ok := s.get(ctx, key); ok {
					return false, existing
				}
				// Key expired between SetNX and Get; retry once.
				rctx2, cancel2 := context.WithTimeout(ctx, idempotencyRedisOpTimeout)
				claimed2, setErr2 := s.rdb.SetNX(rctx2, key, encoded, idempotencyInFlightTTL).Result()
				cancel2()
				if setErr2 == nil && claimed2 {
					return true, idempotencyRecord{}
				}
				if existing, ok := s.get(ctx, key); ok {
					return false, existing
				}
				return false, placeholder
			}
		}
		// Redis unavailable: fall through to bounded in-memory claim.
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.entries[key]; ok {
		if existing.ExpiresAt.IsZero() || now.Before(existing.ExpiresAt) {
			return false, existing
		}
		delete(s.entries, key)
	}
	s.evictIfFullLocked(now)
	s.entries[key] = placeholder
	return true, idempotencyRecord{}
}

func (s *idempotencyStore) release(ctx context.Context, key string) {
	if s.rdb != nil {
		rctx, cancel := context.WithTimeout(ctx, idempotencyRedisOpTimeout)
		_ = s.rdb.Del(rctx, key).Err()
		cancel()
	}
	s.mu.Lock()
	delete(s.entries, key)
	s.mu.Unlock()
}

func (s *idempotencyStore) set(ctx context.Context, key string, rec idempotencyRecord) {
	rec.InProgress = false
	if s.rdb != nil {
		if encoded, err := json.Marshal(rec); err == nil {
			rctx, cancel := context.WithTimeout(ctx, idempotencyRedisOpTimeout)
			err = s.rdb.Set(rctx, key, encoded, s.ttl).Err()
			cancel()
			if err == nil {
				return
			}
		}
		// Redis unavailable: fall through to bounded in-memory cache.
	}

	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evictIfFullLocked(now)

	cp := rec
	if rec.Body != nil {
		cp.Body = append([]byte(nil), rec.Body...)
	}
	s.entries[key] = cp
}

func (s *idempotencyStore) evictIfFullLocked(now time.Time) {
	if len(s.entries) < s.maxEntries {
		return
	}
	for k, v := range s.entries {
		if !v.ExpiresAt.IsZero() && !now.Before(v.ExpiresAt) {
			delete(s.entries, k)
		}
	}
	if len(s.entries) < s.maxEntries {
		return
	}
	var oldestKey string
	var oldestExp time.Time
	first := true
	for k, v := range s.entries {
		if first || v.ExpiresAt.Before(oldestExp) {
			oldestKey = k
			oldestExp = v.ExpiresAt
			first = false
		}
	}
	if !first {
		delete(s.entries, oldestKey)
	}
}

func (s *idempotencyStore) waitForResult(ctx context.Context, key string) (idempotencyRecord, bool) {
	deadline := time.NewTimer(idempotencyWaitMaxDuration)
	defer deadline.Stop()
	ticker := time.NewTicker(idempotencyWaitPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return idempotencyRecord{}, false
		case <-deadline.C:
			return s.get(ctx, key)
		case <-ticker.C:
			rec, ok := s.get(ctx, key)
			if !ok || !rec.InProgress {
				return rec, ok
			}
		}
	}
}

func writeReplayedRecord(w http.ResponseWriter, rec idempotencyRecord, bodyHash string) {
	if rec.BodyHash != bodyHash {
		writeIdempotencyError(w, http.StatusConflict, "idempotency_conflict", "Idempotency-Key reused with different request payload")
		return
	}
	if rec.ContentType != "" {
		w.Header().Set("Content-Type", rec.ContentType)
	}
	w.Header().Set(idempotencyReplayedHeader, "true")
	w.WriteHeader(rec.StatusCode)
	if len(rec.Body) > 0 {
		_, _ = w.Write(rec.Body)
	}
}

// Idempotency enforces server-side HTTP Idempotency-Key deduplication and replay.
// Entries are scoped by (ownerID, method, path, idempotencyKey) and claimed atomically
// via Redis SetNX across replicas (falling back to a bounded TTL in-memory cache).
// Never caches 5xx responses or responses carrying Cache-Control: no-store.
func Idempotency(rdb *redis.Client, ttl time.Duration) func(http.Handler) http.Handler {
	store := newIdempotencyStore(rdb, ttl)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawKey := r.Header.Get(idempotencyKeyHeader)
			if rawKey == "" {
				next.ServeHTTP(w, r)
				return
			}
			if !validIdempotencyKey(rawKey) {
				writeIdempotencyError(w, http.StatusBadRequest, "validation_error", "invalid Idempotency-Key header")
				return
			}
			idemKey := strings.TrimSpace(rawKey)

			// Read request body up to 1 MiB + 1 byte to enforce body cap and compute SHA-256.
			var bodyBytes []byte
			if r.Body != nil {
				limited := io.LimitReader(r.Body, maxIdempotencyBodyBytes+1)
				var err error
				bodyBytes, err = io.ReadAll(limited)
				_ = r.Body.Close()
				if err != nil {
					writeIdempotencyError(w, http.StatusBadRequest, "validation_error", "failed to read request body")
					return
				}
				if len(bodyBytes) > maxIdempotencyBodyBytes {
					writeIdempotencyError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds 1 MiB limit")
					return
				}
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

			sum := sha256.Sum256(bodyBytes)
			bodyHash := hex.EncodeToString(sum[:])

			ownerID := "anonymous"
			if sess := SessionFrom(r.Context()); sess != nil && sess.OwnerID != "" {
				ownerID = sess.OwnerID
			}
			cacheKey := buildIdempotencyCacheKey(ownerID, r.Method, r.URL.Path, idemKey)

			unlock := store.lockKey(cacheKey)
			defer unlock()

			claimed, existing := store.claim(r.Context(), cacheKey, bodyHash)
			if !claimed {
				if existing.InProgress {
					if existing.BodyHash != bodyHash {
						writeIdempotencyError(w, http.StatusConflict, "idempotency_conflict", "Idempotency-Key reused with different request payload")
						return
					}
					// Wait briefly for the sibling replica to finish writing the response.
					rec, ok := store.waitForResult(r.Context(), cacheKey)
					if ok && !rec.InProgress {
						writeReplayedRecord(w, rec, bodyHash)
						return
					}
					if ok && rec.InProgress {
						writeIdempotencyError(w, http.StatusConflict, "idempotency_in_progress", "a request with this Idempotency-Key is currently in progress")
						return
					}
					// Previous owner released on error; try claiming once more.
					claimed, existing = store.claim(r.Context(), cacheKey, bodyHash)
					if !claimed {
						if !existing.InProgress {
							writeReplayedRecord(w, existing, bodyHash)
							return
						}
						writeIdempotencyError(w, http.StatusConflict, "idempotency_in_progress", "a request with this Idempotency-Key is currently in progress")
						return
					}
				} else {
					writeReplayedRecord(w, existing, bodyHash)
					return
				}
			}

			persisted := false
			defer func() {
				if !persisted {
					store.release(context.Background(), cacheKey)
				}
			}()

			capWriter := &idempotencyResponseCapture{
				ResponseWriter: w,
				statusCode:     http.StatusOK,
			}
			next.ServeHTTP(capWriter, r)

			status := capWriter.statusCode
			if status >= 500 || capWriter.overflow || hasNoStoreCacheControl(capWriter.Header().Values("Cache-Control")) {
				return
			}
			store.set(context.WithoutCancel(r.Context()), cacheKey, idempotencyRecord{
				BodyHash:    bodyHash,
				StatusCode:  status,
				ContentType: capWriter.Header().Get("Content-Type"),
				Body:        capWriter.buf.Bytes(),
				ExpiresAt:   store.now().Add(store.ttl),
			})
			persisted = true
		})
	}
}

func validIdempotencyKey(raw string) bool {
	if len(raw) == 0 || len(raw) > maxIdempotencyKeyLen {
		return false
	}
	if strings.TrimSpace(raw) == "" {
		return false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func buildIdempotencyCacheKey(ownerID, method, path, idemKey string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	h := sha256.New()
	for _, part := range []string{ownerID, method, path, idemKey} {
		fmt.Fprintf(h, "%d:%s|", len(part), part)
	}
	return idempotencyRedisKeyPrefix + hex.EncodeToString(h.Sum(nil))
}

func hasNoStoreCacheControl(values []string) bool {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "no-store") {
				return true
			}
		}
	}
	return false
}

func writeIdempotencyError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

type idempotencyResponseCapture struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
	buf         bytes.Buffer
	overflow    bool
}

func (c *idempotencyResponseCapture) WriteHeader(code int) {
	if !c.wroteHeader {
		c.statusCode = code
		c.wroteHeader = true
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *idempotencyResponseCapture) Write(p []byte) (int, error) {
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	if !c.overflow {
		if c.buf.Len()+len(p) <= maxIdempotencyBodyBytes {
			_, _ = c.buf.Write(p)
		} else {
			c.overflow = true
			c.buf.Reset()
		}
	}
	return c.ResponseWriter.Write(p)
}

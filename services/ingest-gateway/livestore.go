package main

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const liveKeyPrefix = "live:device:"

// LiveStore holds volatile live device locations. Never backed by Postgres.
type LiveStore interface {
	Set(ctx context.Context, deviceID string, payload []byte, ttl time.Duration) error
	Get(ctx context.Context, deviceID string) ([]byte, bool, error)
	Delete(ctx context.Context, deviceID string) error
}

// RedisLiveStore persists live state under live:device:{id} with TTL.
// If client is nil, an in-memory TTL map is used (tests / local).
type RedisLiveStore struct {
	client *redis.Client
	mem    *memoryTTLMap
}

// NewLiveStore returns a Redis-backed store, or in-memory when client is nil.
func NewLiveStore(client *redis.Client) *RedisLiveStore {
	s := &RedisLiveStore{client: client}
	if client == nil {
		s.mem = newMemoryTTLMap()
	}
	return s
}

func liveKey(deviceID string) string {
	return liveKeyPrefix + deviceID
}

func (s *RedisLiveStore) Set(ctx context.Context, deviceID string, payload []byte, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = 90 * time.Second
	}
	if s.client == nil {
		s.mem.Set(liveKey(deviceID), payload, ttl)
		return nil
	}
	return s.client.Set(ctx, liveKey(deviceID), payload, ttl).Err()
}

func (s *RedisLiveStore) Get(ctx context.Context, deviceID string) ([]byte, bool, error) {
	if s.client == nil {
		v, ok := s.mem.Get(liveKey(deviceID))
		return v, ok, nil
	}
	b, err := s.client.Get(ctx, liveKey(deviceID)).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

func (s *RedisLiveStore) Delete(ctx context.Context, deviceID string) error {
	if s.client == nil {
		s.mem.Delete(liveKey(deviceID))
		return nil
	}
	return s.client.Del(ctx, liveKey(deviceID)).Err()
}

type memoryEntry struct {
	payload []byte
	expiry  time.Time
}

type memoryTTLMap struct {
	mu   sync.Mutex
	data map[string]memoryEntry
	now  func() time.Time
}

func newMemoryTTLMap() *memoryTTLMap {
	return &memoryTTLMap{
		data: make(map[string]memoryEntry),
		now:  time.Now,
	}
}

func (m *memoryTTLMap) Set(key string, payload []byte, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := append([]byte(nil), payload...)
	m.data[key] = memoryEntry{payload: cp, expiry: m.now().Add(ttl)}
}

func (m *memoryTTLMap) Get(key string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.data[key]
	if !ok {
		return nil, false
	}
	if !e.expiry.After(m.now()) {
		delete(m.data, key)
		return nil, false
	}
	return append([]byte(nil), e.payload...), true
}

func (m *memoryTTLMap) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
}

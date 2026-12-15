package main

import (
	"context"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
)

const (
	redisLiveWSClientsKey     = "metrics:live_ws_clients"
	redisLiveWSClientsTTL     = 5 * time.Minute
	redisLiveWSClientsRefresh = 90 * time.Second
)

// LiveHub fans volatile live updates and alert events out to authorized live clients.
type LiveHub struct {
	mu          sync.RWMutex
	clients     map[*liveClient]struct{}
	rdb         *redis.Client
	stopRefresh chan struct{}

	redisSyncMu sync.Mutex
}

type liveClient struct {
	conn      *websocket.Conn
	ownerID   string // owner-session scoped; receives events strictly for this owner's devices
	scope     string // non-wildcard dev device scope (when ownerID is empty)
	send      chan []byte
	closeOnce sync.Once
}

func (c *liveClient) closeSend() {
	c.closeOnce.Do(func() {
		close(c.send)
	})
}

// NewLiveHub creates an empty hub.
func NewLiveHub() *LiveHub {
	return &LiveHub{clients: make(map[*liveClient]struct{})}
}

// SetRedis attaches an optional Redis client used to publish and periodically refresh
// live WS client counts without expiring active long-lived connections.
func (h *LiveHub) SetRedis(rdb *redis.Client) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.stopRefresh != nil {
		close(h.stopRefresh)
		h.stopRefresh = nil
	}
	h.rdb = rdb
	var stop chan struct{}
	if rdb != nil {
		stop = make(chan struct{})
		h.stopRefresh = stop
	}
	h.mu.Unlock()

	if rdb != nil {
		h.syncRedisClientCount()
		go h.refreshLoop(stop)
	}
}

func (h *LiveHub) refreshLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(redisLiveWSClientsRefresh)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			h.syncRedisClientCount()
		}
	}
}

// syncRedisClientCount serializes Redis writes and re-reads the current count so concurrent
// connect/disconnect events can never overwrite a newer count with an older snapshot.
func (h *LiveHub) syncRedisClientCount() {
	if h == nil {
		return
	}
	h.redisSyncMu.Lock()
	defer h.redisSyncMu.Unlock()

	h.mu.RLock()
	rdb := h.rdb
	count := len(h.clients)
	h.mu.RUnlock()
	if rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = rdb.Set(ctx, redisLiveWSClientsKey, count, redisLiveWSClientsTTL).Err()
}

func (h *LiveHub) register(c *liveClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	hasRedis := h.rdb != nil
	h.mu.Unlock()
	if hasRedis {
		h.syncRedisClientCount()
	}
}

func (h *LiveHub) unregister(c *liveClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	removed := false
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		c.closeSend()
		removed = true
	}
	hasRedis := h.rdb != nil
	h.mu.Unlock()
	if removed && hasRedis {
		h.syncRedisClientCount()
	}
}

// ClientCount returns the number of currently registered live subscribers.
func (h *LiveHub) ClientCount() int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// Broadcast sends payload to clients authorized for deviceID (without owner context).
func (h *LiveHub) Broadcast(deviceID string, payload []byte) {
	h.BroadcastToOwner("", deviceID, payload)
}

// BroadcastToOwner sends payload to clients scoped to ownerID or explicitly scoped to deviceID.
func (h *LiveHub) BroadcastToOwner(ownerID, deviceID string, payload []byte) {
	if h == nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if !c.matches(ownerID, deviceID) {
			continue
		}
		select {
		case c.send <- payload:
		default:
			// drop if slow consumer — live fan-out is volatile
		}
	}
}

func (c *liveClient) matches(ownerID, deviceID string) bool {
	if c.ownerID != "" {
		return ownerID != "" && c.ownerID == ownerID
	}
	if c.scope != "" {
		return c.scope == deviceID
	}
	return false
}

// CloseAll cleanly disconnects all active live subscribers during shutdown.
func (h *LiveHub) CloseAll() {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.stopRefresh != nil {
		close(h.stopRefresh)
		h.stopRefresh = nil
	}
	clients := make([]*liveClient, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
		delete(h.clients, c)
		c.closeSend()
	}
	hasRedis := h.rdb != nil
	h.mu.Unlock()
	if hasRedis {
		h.syncRedisClientCount()
	}

	for _, c := range clients {
		if c.conn != nil {
			_ = c.conn.Close()
		}
	}
}

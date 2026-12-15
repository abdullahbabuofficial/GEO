package main

import (
	"sync"

	"github.com/gorilla/websocket"
)

// LiveHub fans volatile live updates and alert events out to authorized live clients.
type LiveHub struct {
	mu      sync.RWMutex
	clients map[*liveClient]struct{}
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

func (h *LiveHub) register(c *liveClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
}

func (h *LiveHub) unregister(c *liveClient) {
	if h == nil || c == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		c.closeSend()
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
	clients := make([]*liveClient, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
		delete(h.clients, c)
		c.closeSend()
	}
	h.mu.Unlock()

	for _, c := range clients {
		if c.conn != nil {
			_ = c.conn.Close()
		}
	}
}

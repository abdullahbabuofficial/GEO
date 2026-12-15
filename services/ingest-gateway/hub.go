package main

import (
	"sync"

	"github.com/gorilla/websocket"
)

// LiveHub fans volatile live updates out to authorized map clients.
type LiveHub struct {
	mu      sync.RWMutex
	clients map[*liveClient]struct{}
}

type liveClient struct {
	conn  *websocket.Conn
	scope string // device id or "*"
	send  chan []byte
}

// NewLiveHub creates an empty hub.
func NewLiveHub() *LiveHub {
	return &LiveHub{clients: make(map[*liveClient]struct{})}
}

func (h *LiveHub) register(c *liveClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
}

func (h *LiveHub) unregister(c *liveClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c.send)
	}
}

// Broadcast sends payload to clients authorized for deviceID.
func (h *LiveHub) Broadcast(deviceID string, payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		if c.scope != "*" && c.scope != deviceID {
			continue
		}
		select {
		case c.send <- payload:
		default:
			// drop if slow consumer — live is volatile
		}
	}
}

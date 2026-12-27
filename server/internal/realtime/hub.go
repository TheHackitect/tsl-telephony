package realtime

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Envelope struct {
	Type      string          `json:"type"`
	GatewayID string          `json:"gateway_id,omitempty"`
	Timestamp int64           `json:"timestamp"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type Client struct {
	ID      string
	IsAdmin bool
	conn    *websocket.Conn
	send    chan []byte
	once    sync.Once
}

func NewClient(conn *websocket.Conn, id string, isAdmin bool) *Client {
	return &Client{
		ID:      id,
		IsAdmin: isAdmin,
		conn:    conn,
		send:    make(chan []byte, 128),
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		c.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (c *Client) SendRaw(data []byte) bool {
	select {
	case c.send <- data:
		return true
	default:
		return false
	}
}

func (c *Client) Close() {
	c.once.Do(func() {
		close(c.send)
		_ = c.conn.Close()
	})
}

type Hub struct {
	mu       sync.RWMutex
	gateways map[string]*Client
	admins   map[*Client]bool
}

func NewHub() *Hub {
	return &Hub{
		gateways: make(map[string]*Client),
		admins:   make(map[*Client]bool),
	}
}

func (h *Hub) RegisterGateway(gwID string, c *Client) {
	h.mu.Lock()
	if old, ok := h.gateways[gwID]; ok && old != c {
		old.Close()
	}
	h.gateways[gwID] = c
	h.mu.Unlock()
	h.BroadcastAdmins("gateway.status", gwID, map[string]any{"online": true})
}

func (h *Hub) UnregisterGateway(gwID string, c *Client) {
	h.mu.Lock()
	removed := false
	if cur, ok := h.gateways[gwID]; ok && cur == c {
		delete(h.gateways, gwID)
		removed = true
	}
	h.mu.Unlock()
	c.Close()
	if removed {
		h.BroadcastAdmins("gateway.status", gwID, map[string]any{"online": false})
	}
}

func (h *Hub) KickGateway(gwID string) {
	h.mu.Lock()
	if cur, ok := h.gateways[gwID]; ok {
		delete(h.gateways, gwID)
		cur.Close()
	}
	h.mu.Unlock()
}

func (h *Hub) IsGatewayOnline(gwID string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	_, ok := h.gateways[gwID]
	return ok
}

func (h *Hub) OnlineGatewayIDs() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]string, 0, len(h.gateways))
	for id := range h.gateways {
		out = append(out, id)
	}
	return out
}

func (h *Hub) OnlineCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.gateways)
}

func (h *Hub) RegisterAdmin(c *Client) {
	h.mu.Lock()
	h.admins[c] = true
	h.mu.Unlock()
}

func (h *Hub) UnregisterAdmin(c *Client) {
	h.mu.Lock()
	delete(h.admins, c)
	h.mu.Unlock()
	c.Close()
}

func (h *Hub) SendToGateway(gwID, msgType string, payload any) bool {
	raw, _ := json.Marshal(payload)
	env := Envelope{Type: msgType, GatewayID: gwID, Timestamp: time.Now().UnixMilli(), Payload: raw}
	data, err := json.Marshal(env)
	if err != nil {
		return false
	}
	h.mu.RLock()
	c, ok := h.gateways[gwID]
	h.mu.RUnlock()
	if !ok {
		return false
	}
	return c.SendRaw(data)
}

func (h *Hub) BroadcastAdmins(msgType, gwID string, payload any) {
	raw, _ := json.Marshal(payload)
	env := Envelope{Type: msgType, GatewayID: gwID, Timestamp: time.Now().UnixMilli(), Payload: raw}
	data, err := json.Marshal(env)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for a := range h.admins {
		a.SendRaw(data)
	}
}

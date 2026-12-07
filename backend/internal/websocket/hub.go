package websocket

import (
	"encoding/json"
	"github.com/gorilla/websocket"
	"net/http"
	"simcomtrack/backend/internal/models"
	"sync"
	"time"
)

type Client struct {
	Hub                     *Hub
	Conn                    *websocket.Conn
	Send                    chan []byte
	UserID, SessionID, Role string
	Valid                   func() bool
}
type Hub struct {
	mu            sync.Mutex
	clients       map[*Client]bool
	Authorize     func(*Client, models.WSMessage) bool
	ResolveDevice func(models.WSMessage) func(*Client) bool
}

func NewHub() *Hub  { return &Hub{clients: make(map[*Client]bool)} }
func (h *Hub) Run() {} // compatibility: hub operations are serialized under a single mutex.
func (h *Hub) remove(c *Client) {
	if h.clients[c] {
		delete(h.clients, c)
		close(c.Send)
		c.Conn.Close()
	}
}
func (h *Hub) broadcast(msg models.WSMessage, allowed func(*Client) bool) {
	payload, e := json.Marshal(msg)
	if e != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if !allowed(c) {
			continue
		}
		if c.Valid != nil && !c.Valid() {
			h.remove(c)
			continue
		}
		select {
		case c.Send <- payload:
		default:
			h.remove(c)
		}
	}
}
func (h *Hub) BroadcastToUser(user string, msg models.WSMessage) {
	h.broadcast(msg, func(c *Client) bool { return c.UserID == user })
}
func (h *Hub) BroadcastAll(msg models.WSMessage) {
	h.broadcast(msg, func(c *Client) bool { return c.Role == "admin" })
}
func (h *Hub) BroadcastDevice(owner string, msg models.WSMessage) {
	if h.ResolveDevice != nil {
		h.broadcast(msg, h.ResolveDevice(msg))
		return
	}
	h.broadcast(msg, func(c *Client) bool {
		if h.Authorize != nil {
			return h.Authorize(c, msg)
		}
		return c.Role == "admin" || owner != "" && c.UserID == owner
	})
}
func (h *Hub) EvictSession(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if c.SessionID == id {
			h.remove(c)
		}
	}
}
func (h *Hub) EvictUserPreviousSessions(user, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if c.UserID == user && c.SessionID != id {
			h.remove(c)
		}
	}
}
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		h.remove(c)
	}
}
func (c *Client) ReadPump() {
	defer func() { c.Hub.mu.Lock(); c.Hub.remove(c); c.Hub.mu.Unlock() }()
	c.Conn.SetReadLimit(4096)
	c.Conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	c.Conn.SetPongHandler(func(string) error { return c.Conn.SetReadDeadline(time.Now().Add(70 * time.Second)) })
	for {
		if _, _, e := c.Conn.ReadMessage(); e != nil {
			return
		}
	}
}
func (c *Client) WritePump() {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	defer c.Conn.Close()
	for {
		select {
		case message, ok := <-c.Send:
			if !ok {
				return
			}
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if e := c.Conn.WriteMessage(websocket.TextMessage, message); e != nil {
				return
			}
		case <-ticker.C:
			if c.Valid != nil && !c.Valid() {
				return
			}
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if e := c.Conn.WriteMessage(websocket.PingMessage, nil); e != nil {
				return
			}
		}
	}
}
func ServeWS(h *Hub, w http.ResponseWriter, r *http.Request, user, session, role string, valid func() bool) {
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	conn, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	c := &Client{Hub: h, Conn: conn, Send: make(chan []byte, 64), UserID: user, SessionID: session, Role: role, Valid: valid}
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
	go c.WritePump()
	go c.ReadPump()
}

// Package realtime pushes alerts to connected WebSocket clients.
package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"geofence-api/internal/models"
)

const (
	// broadcastBuffer is how many alerts can queue up before Publish starts
	// dropping. Publish never blocks the HTTP handler that raised the alert.
	broadcastBuffer = 1024
	// clientBuffer is how many alerts one slow client may fall behind before
	// it is disconnected (it can reconnect and read the history endpoint).
	clientBuffer = 64

	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = 45 * time.Second // must be shorter than pongWait
	maxMsgSize = 1024             // clients only send small control frames
)

// Hub fans alerts out to every connected client. A single goroutine (Run)
// owns the client set, so no locks are needed.
type Hub struct {
	upgrader   websocket.Upgrader
	register   chan *client
	unregister chan *client
	broadcast  chan []byte
	connected  atomic.Int64
}

type client struct {
	conn *websocket.Conn
	send chan []byte
}

// NewHub creates a hub. originAllowed decides which browser origins may
// connect; nil allows every origin.
func NewHub(originAllowed func(origin string) bool) *Hub {
	return &Hub{
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				return origin == "" || originAllowed == nil || originAllowed(origin)
			},
		},
		register:   make(chan *client),
		unregister: make(chan *client),
		broadcast:  make(chan []byte, broadcastBuffer),
	}
}

// Run processes hub events until ctx is cancelled, then closes every client.
func (h *Hub) Run(ctx context.Context) {
	clients := map[*client]struct{}{}
	drop := func(c *client) {
		if _, ok := clients[c]; ok {
			delete(clients, c)
			close(c.send) // tells the client's write loop to say goodbye
			h.connected.Add(-1)
		}
	}

	for {
		select {
		case <-ctx.Done():
			for c := range clients {
				drop(c)
			}
			return
		case c := <-h.register:
			clients[c] = struct{}{}
			h.connected.Add(1)
		case c := <-h.unregister:
			drop(c)
		case msg := <-h.broadcast:
			for c := range clients {
				select {
				case c.send <- msg:
				default:
					slog.Warn("websocket client too slow, disconnecting", "remote", c.conn.RemoteAddr().String())
					drop(c)
				}
			}
		}
	}
}

// Publish queues an alert for delivery and returns immediately.
func (h *Hub) Publish(alert models.AlertMessage) {
	payload, err := json.Marshal(alert)
	if err != nil {
		slog.Error("encode alert", "error", err)
		return
	}
	select {
	case h.broadcast <- payload:
	default:
		// The alert is already stored in the database, so nothing is lost;
		// clients can catch up from GET /alerts/history.
		slog.Warn("alert broadcast queue full, dropping live delivery", "event_id", alert.EventID)
	}
}

// Connected returns the number of connected clients.
func (h *Hub) Connected() int { return int(h.connected.Load()) }

// ServeWS upgrades the request to a WebSocket and registers the client.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already wrote the HTTP error
	}
	c := &client{conn: conn, send: make(chan []byte, clientBuffer)}

	select {
	case h.register <- c:
	case <-r.Context().Done():
		conn.Close()
		return
	}
	go c.writeLoop()
	go c.readLoop(h)
}

// readLoop exists to notice disconnects and answer pings; alerts only flow
// from server to client.
func (c *client) readLoop(h *Hub) {
	defer func() {
		h.unregister <- c
		c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMsgSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
		// Any message from the client (e.g. an app-level "ping") proves it
		// is alive.
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
	}
}

func (c *client) writeLoop() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, ""))
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

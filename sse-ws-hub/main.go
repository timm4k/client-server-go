package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime"
	"time"

	"github.com/gorilla/websocket"
)

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	unregister chan *Client
	stop       chan struct{}
	done       chan struct{}
}

func newHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan []byte, 256),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		stop:       make(chan struct{}),
		done:       make(chan struct{}),
	}
}

func (h *Hub) remove(c *Client) {
	if h.clients[c] {
		delete(h.clients, c)
		close(c.send)
		c.conn.Close()
		log.Println("[WS] disconnected")
	}
}

func (h *Hub) Run() {
	defer close(h.done)
	for {
		select {
		case <-h.stop:
			for c := range h.clients {
				h.remove(c)
			}
			return
		case c := <-h.register:
			h.clients[c] = true
			log.Println("[WS] connected")
		case c := <-h.unregister:
			h.remove(c)
		case message := <-h.broadcast:
			for c := range h.clients {
				select {
				case c.send <- message:
				default:
					h.remove(c)
				}
			}
		}
	}
}

type Client struct {
	hub  *Hub
	conn *websocket.Conn
	send chan []byte
}

func (c *Client) readPump() {
	defer func() {
		c.conn.Close()
		select {
		case c.hub.unregister <- c:
		case <-c.hub.stop:
		}
	}()
	c.conn.SetReadLimit(65536)
	for {
		kind, message, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.TextMessage {
			select {
			case c.hub.broadcast <- message:
			case <-c.hub.stop:
				return
			}
		}
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()
	for message := range c.send {
		if err := c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return
		}
		if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
			return
		}
	}
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func (h *Hub) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("upgrade:", err)
		return
	}
	c := &Client{
		hub:  h,
		conn: conn,
		send: make(chan []byte, 256),
	}
	select {
	case h.register <- c:
	case <-h.stop:
		conn.Close()
		return
	}
	go c.writePump()
	c.readPump()
}

func metrics(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	log.Println("[SSE] connected")
	defer log.Println("[SSE] disconnected; ticker stopped")
	for {
		select {
		case <-r.Context().Done():
			return
		case now := <-ticker.C:
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			payload, err := json.Marshal(struct {
				Time       string  `json:"time"`
				Goroutines int     `json:"goroutines"`
				AllocMB    float64 `json:"alloc_mb"`
			}{
				Time:       now.Format(time.RFC3339),
				Goroutines: runtime.NumGoroutine(),
				AllocMB:    float64(mem.Alloc) / 1024 / 1024,
			})
			if err != nil {
				log.Println("metrics JSON:", err)
				return
			}
			controller := http.NewResponseController(w)
			deadline := time.Now().Add(10 * time.Second)
			if err := controller.SetWriteDeadline(deadline); err != nil && err != http.ErrNotSupported {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func routes(hub *Hub) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/metrics/stream", metrics)
	mux.HandleFunc("GET /api/v1/ws", hub.serveWS)
	return mux
}

func main() {
	hub := newHub()
	go hub.Run()
	mux := routes(hub)
	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Println("SSE & WebSocket Gateway: http://localhost:8080; Hub started")
	log.Fatal(server.ListenAndServe())
}

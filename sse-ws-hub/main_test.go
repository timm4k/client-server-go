package main

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestBroadcast(t *testing.T) {
	h := newHub()
	go h.Run()
	defer func() {
		close(h.stop)
		<-h.done
	}()
	s := httptest.NewServer(routes(h))
	defer s.Close()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/api/v1/ws"
	a, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.WriteMessage(websocket.TextMessage, []byte("a-ready")); err != nil {
		t.Fatal(err)
	}
	a.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, msg, err := a.ReadMessage(); err != nil || string(msg) != "a-ready" {
		t.Fatalf("registration: message=%q error=%v", msg, err)
	}
	b, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err := b.WriteMessage(websocket.TextMessage, []byte("ready")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*websocket.Conn{a, b} {
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, msg, err := c.ReadMessage(); err != nil || string(msg) != "ready" {
			t.Fatalf("ready message=%q error=%v", msg, err)
		}
	}
	if err = a.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*websocket.Conn{a, b} {
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, msg, err := c.ReadMessage()
		if err != nil || string(msg) != "hello" {
			t.Fatalf("message=%q error=%v", msg, err)
		}
	}
}

func TestSSE(t *testing.T) {
	h := newHub()
	s := httptest.NewServer(routes(h))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", s.URL+"/api/v1/metrics/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(r.Header)
	}
	scanner := bufio.NewScanner(r.Body)
	if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "data: {") {
		t.Fatal("missing event")
	}
}

func TestSSEDisconnect(t *testing.T) {
	finished := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/metrics/stream", func(w http.ResponseWriter, r *http.Request) {
		defer close(finished)
		metrics(w, r)
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	client := s.Client()
	client.Timeout = 5 * time.Second
	r, err := client.Get(s.URL + "/api/v1/metrics/stream")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("SSE handler did not exit after disconnect")
	}
}

func TestStoppedHubClosesWebSocket(t *testing.T) {
	h := newHub()
	go h.Run()
	s := httptest.NewServer(routes(h))
	defer s.Close()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "/api/v1/ws"
	c, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		close(h.stop)
		<-h.done
		t.Fatal(err)
	}
	defer c.Close()
	close(h.stop)
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("Hub did not stop")
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := c.ReadMessage(); err == nil {
		t.Fatal("connection remained open")
	}
}

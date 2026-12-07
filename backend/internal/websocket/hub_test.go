package websocket

import (
	"simcomtrack/backend/internal/models"
	"sync"
	"testing"
)

func TestPrivateTelemetryAndConcurrentBroadcast(t *testing.T) {
	h := NewHub()
	a := &Client{UserID: "a", Role: "user", Send: make(chan []byte, 1024)}
	b := &Client{UserID: "b", Role: "user", Send: make(chan []byte, 1024)}
	admin := &Client{UserID: "admin", Role: "admin", Send: make(chan []byte, 1024)}
	h.clients[a] = true
	h.clients[b] = true
	h.clients[admin] = true
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); h.BroadcastDevice("a", models.WSMessage{Type: "TELEMETRY_UPDATE"}) }()
	}
	wg.Wait()
	if len(a.Send) != 50 || len(admin.Send) != 50 || len(b.Send) != 0 {
		t.Fatal("telemetry leaked or dropped")
	}
}

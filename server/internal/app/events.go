package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/denuemaster/nextwebif/server/internal/enigma"
)

// Hub polls the receiver once for all connected browsers and pushes changes
// via Server-Sent Events. Polling only runs while someone is connected, which
// keeps the load on the box minimal.
type Hub struct {
	e2      enigma.Adapter
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	poke    chan struct{}
	running bool
	last    map[string]string
}

func NewHub(e2 enigma.Adapter) *Hub {
	return &Hub{e2: e2, clients: map[chan []byte]struct{}{}, poke: make(chan struct{}, 1), last: map[string]string{}}
}

func (h *Hub) Poke() {
	select {
	case h.poke <- struct{}{}:
	default:
	}
}

func (h *Hub) broadcast(event string, v any, force bool) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !force && h.last[event] == string(data) {
		return
	}
	h.last[event] = string(data)
	msg := []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", event, data))
	for c := range h.clients {
		select {
		case c <- msg:
		default: // slow client, drop
		}
	}
}

func (h *Hub) loop() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	n, fails := 0, 0
	for {
		h.mu.Lock()
		if len(h.clients) == 0 {
			h.running = false
			h.last = map[string]string{}
			h.mu.Unlock()
			return
		}
		h.mu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		st, err := h.e2.Status(ctx)
		if err == nil {
			// back online: forget the offline state, otherwise a status that did
			// not change would be deduplicated and the UI stayed "offline"
			h.mu.Lock()
			wasOffline := h.last["offline"] != ""
			delete(h.last, "offline")
			h.mu.Unlock()
			h.broadcast("status", st, wasOffline || fails > 0)
			fails = 0
		} else {
			fails++
			// enigma2 is single threaded: in standby it is regularly busy for a
			// few seconds (EPG import, AutoTimer, …). Only report a real outage.
			if fails >= 3 {
				h.mu.Lock()
				delete(h.last, "status")
				h.mu.Unlock()
				h.broadcast("offline", map[string]string{"error": "Receiver antwortet nicht (" + err.Error() + ")"}, false)
			}
		}
		if err == nil && n%2 == 0 {
			if sig, err := h.e2.Signal(ctx); err == nil {
				h.broadcast("signal", sig, false)
			}
		}
		cancel()
		n++
		select {
		case <-tick.C:
		case <-h.poke:
			time.Sleep(350 * time.Millisecond) // give enigma2 a moment after zapping
		}
	}
}

func (h *Hub) ServeSSE(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	c := make(chan []byte, 16)
	h.mu.Lock()
	h.clients[c] = struct{}{}
	// replay last known state so a new tab renders immediately
	for ev, data := range h.last {
		c <- []byte(fmt.Sprintf("event: %s\ndata: %s\n\n", ev, data))
	}
	if !h.running {
		h.running = true
		go h.loop()
	}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
	}()
	fmt.Fprint(w, "retry: 3000\n\n")
	fl.Flush()
	keep := time.NewTicker(25 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-c:
			w.Write(msg)
			fl.Flush()
		case <-keep.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

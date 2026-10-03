package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

type orderNote struct {
	Reference string  `json:"reference"`
	Name      string  `json:"name"`
	Total     float64 `json:"total"`
}

// OrderHub fans a new order out to the admin screens that are open.
type OrderHub struct {
	mu   sync.Mutex
	subs map[chan orderNote]struct{}
}

func NewOrderHub() *OrderHub {
	return &OrderHub{subs: map[chan orderNote]struct{}{}}
}

func (h *OrderHub) Publish(n orderNote) {
	if h == nil || n.Reference == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- n:
		default:
		}
	}
}

func (h *OrderHub) Subscribe() (<-chan orderNote, func()) {
	ch := make(chan orderNote, 4)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	cancel := func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
	return ch, cancel
}

func (h *Handlers) AdminOrderLive(w http.ResponseWriter, r *http.Request) {
	if h.OrdersLive == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	notes, cancel := h.OrdersLive.Subscribe()
	defer cancel()

	fmt.Fprintf(w, ": connected\n\n")
	if err := rc.Flush(); err != nil {
		return
	}

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case note := <-notes:
			payload, err := json.Marshal(note)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: order\ndata: %s\n\n", payload)
			if err := rc.Flush(); err != nil {
				return
			}
		case <-ticker.C:
			fmt.Fprintf(w, ": keepalive\n\n")
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}

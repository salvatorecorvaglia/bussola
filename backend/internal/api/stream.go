package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"bussola/internal/ledger"
)

type hub struct {
	lifecycle  chan struct{}
	mu         sync.Mutex
	clients    map[chan []byte]struct{}
	latest     []byte
	cancel     context.CancelFunc
	generation uint64
	poll       func(context.Context) (ledger.Record, int)
	interval   time.Duration
}

func newHub(poll func(context.Context) (ledger.Record, int)) *hub {
	return &hub{lifecycle: make(chan struct{}, 1), clients: make(map[chan []byte]struct{}), poll: poll, interval: 3500 * time.Millisecond}
}

func (h *hub) subscribe() chan []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= 512 {
		return nil
	}
	ch := make(chan []byte, 1)
	h.clients[ch] = struct{}{}
	if len(h.clients) == 1 {
		ctx, cancel := context.WithCancel(context.Background())
		h.cancel = cancel
		h.generation++
		go h.run(ctx, h.generation)
	} else if h.latest != nil {
		ch <- h.latest
	}
	return ch
}

func (h *hub) remove(ch chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, ch)
	if len(h.clients) == 0 {
		h.cancel()
		h.latest = nil
	}
}

func (h *hub) run(ctx context.Context, generation uint64) {
	select {
	case h.lifecycle <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-h.lifecycle }()
	if ctx.Err() != nil {
		return
	}
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()
	for {
		attempt, cancel := context.WithTimeout(ctx, 15*time.Second)
		data, status := h.poll(attempt)
		cancel()
		if ctx.Err() != nil {
			return
		}
		body, err := json.Marshal(data)
		frame := []byte("event: unavailable\ndata: {}\n\n")
		if err == nil && status == 200 {
			frame = append(append([]byte("data: "), body...), '\n', '\n')
		}
		h.mu.Lock()
		if generation != h.generation || len(h.clients) == 0 {
			h.mu.Unlock()
			return
		}
		h.latest = frame
		for ch := range h.clients {
			// Replace unread frames rather than blocking the network poller.
			select {
			case <-ch:
			default:
			}
			ch <- frame
		}
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (h *hub) serve(w http.ResponseWriter, r *http.Request) {
	ch := h.subscribe()
	if ch == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(503)
		json.NewEncoder(w).Encode(ledger.Record{"code": 503, "error": "stream capacity reached"})
		return
	}
	defer h.remove(ch)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(w)
	write := func(frame []byte) bool {
		controller.SetWriteDeadline(time.Now().Add(25 * time.Second))
		_, err := w.Write(frame)
		return err == nil && controller.Flush() == nil
	}
	if !write([]byte("retry: 3500\n\n")) {
		return
	}
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			if !write([]byte(": keepalive\n\n")) {
				return
			}
		case frame := <-ch:
			if !write(frame) {
				return
			}
		}
	}
}

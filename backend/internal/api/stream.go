package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"bussola/internal/explorer"
	"bussola/internal/ledger"
)

// Each audience pays for encoding once per poll. A compact-only hub never
// serializes the full transaction trees. Both forms share one ledger snapshot.
type snapshotFrame struct {
	full, compact func() []byte
}

func newFrame(data *explorer.Dashboard, err error) *snapshotFrame {
	return &snapshotFrame{
		full: sync.OnceValue(func() []byte { return encodeFrame(data, err) }),
		compact: sync.OnceValue(func() []byte {
			if data == nil {
				return encodeFrame(nil, err)
			}
			summary := *data
			if rows := data.Transactions; rows != nil {
				items := make([]any, len(rows))
				for i, raw := range rows {
					tx := ledger.Object(raw)
					item := ledger.Record{}
					for _, key := range []string{"id", "sender", "tx-type", "operation", "created-asset-index", "created-application-index", "confirmed-round"} {
						if value, ok := tx[key]; ok {
							item[key] = value
						}
					}
					items[i] = item
				}
				summary.Transactions = items
			}
			return encodeFrame(&summary, err)
		}),
	}
}
func encodeFrame(data *explorer.Dashboard, err error) []byte {
	if err == nil {
		if body, err := json.Marshal(data); err == nil {
			return append(append([]byte("data: "), body...), '\n', '\n')
		}
	}
	return []byte("event: unavailable\ndata: {}\n\n")
}

type hub struct {
	limit      int
	peers      map[string]int
	lifecycle  chan struct{}
	mu         sync.Mutex
	clients    map[chan *snapshotFrame]struct{}
	latest     *snapshotFrame
	cancel     context.CancelFunc
	generation uint64
	poll       func(context.Context) (*explorer.Dashboard, error)
	interval   time.Duration
}

func newHub(poll func(context.Context) (*explorer.Dashboard, error)) *hub {
	return &hub{limit: 512, peers: make(map[string]int), lifecycle: make(chan struct{}, 1), clients: make(map[chan *snapshotFrame]struct{}), poll: poll, interval: 3500 * time.Millisecond}
}

func (h *hub) subscribe(peer string) chan *snapshotFrame {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= 512 || h.peers[peer] >= h.limit {
		return nil
	}
	ch := make(chan *snapshotFrame, 1)
	h.clients[ch] = struct{}{}
	h.peers[peer]++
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

func (h *hub) remove(ch chan *snapshotFrame, peer string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, ch)
	h.peers[peer]--
	if h.peers[peer] == 0 {
		delete(h.peers, peer)
	}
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
		data, err := h.poll(attempt)
		cancel()
		if ctx.Err() != nil {
			return
		}
		frame := newFrame(data, err)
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

func (h *hub) serve(w http.ResponseWriter, r *http.Request, peer string) {
	view := r.URL.Query().Get("view")
	if view != "" && view != "compact" {
		respond(w, nil, 400)
		return
	}
	ch := h.subscribe(peer)
	if ch == nil {
		respond(w, ledger.Record{"error": "stream capacity reached"}, 503)
		return
	}
	defer h.remove(ch, peer)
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
			encode := frame.full
			if view == "compact" {
				encode = frame.compact
			}
			if !write(encode()) {
				return
			}
		}
	}
}

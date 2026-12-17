package explorer

import (
	"bussola/internal/ledger"
	"context"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"
)

type snapshot struct {
	mu   sync.Mutex
	data ledger.Record
	at   time.Time
}

// Retain only complete snapshots. Never mix cached metrics with a newer feed.
func (n Service) Dashboard(ctx context.Context) (ledger.Record, int) {
	started := time.Now()
	data, code := n.dashboard(ctx)
	if ctx.Err() == context.Canceled {
		return nil, 504
	}
	if ctx.Err() == context.DeadlineExceeded {
		data, code = nil, 504
	}
	data, code = n.snapshot.resolve(data, code, started, time.Now())
	slog.Debug("dashboard refresh", "network", n.network, "status", code, "stale", data["stale"] == true, "elapsed", time.Since(started))
	return data, code
}

func (s *snapshot) resolve(data ledger.Record, code int, started, now time.Time) (ledger.Record, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code == 200 && data["stake"] != nil && data["warning"] == nil && data["round"] != nil {
		if started.After(s.at) {
			s.data = maps.Clone(data)
			s.at = started
		}
	} else if (code == 429 || code >= 500 || code == 200 && data["degraded"] == true) && s.data != nil && now.Sub(s.at) <= 30*time.Second {
		cached := maps.Clone(s.data)
		cached["stale"] = true
		cached["asOf"] = s.at.UTC().Format(time.RFC3339)
		cached["warning"] = "Upstream unavailable. Showing cached activity from " + s.at.UTC().Format("15:04:05 UTC")
		return cached, 200
	}
	return data, code
}

func (n Service) dashboard(ctx context.Context) (ledger.Record, int) {
	status, c := n.get(ctx, "ALGOD", "/v2/status", 3)
	if c != 200 {
		return nil, c
	}
	round, ok := ledger.CheckedUint(status["last-round"])
	if !ok {
		return nil, 502
	}
	var supply ledger.Record
	var supplyCode int
	var pending sync.WaitGroup
	pending.Go(func() { supply, supplyCode = n.get(ctx, "ALGOD", "/v2/ledger/supply", 3) })
	headers, headersCode := n.get(ctx, "INDEXER", fmt.Sprintf("/v2/block-headers?min-round=%d&max-round=%d&limit=41", round-min(round, 40), round), 3)
	pending.Wait()
	out := ledger.Record{"round": status["last-round"], "stake": supply["online-money"]}
	if _, ok := ledger.CheckedUint(supply["online-money"]); supplyCode != 200 || !ok {
		out["stake"] = nil
		out["warning"] = "Online stake unavailable"
		out["degraded"] = true
	}
	if headersCode != 200 {
		out["degraded"] = true
	}
	records := ledger.List(headers["blocks"])
	if len(records) == 0 {
		records = ledger.List(headers["block-headers"])
	}
	if len(records) == 0 {
		out["warning"] = "No indexed headers"
		return out, 200
	}
	for _, raw := range records {
		if !ledger.Header(ledger.Object(raw)) {
			return nil, 502
		}
	}
	metrics(out, records, round)
	n.collect(ctx, out, records)
	return out, 200
}

func metrics(out ledger.Record, records []any, round uint64) {
	last := ledger.Object(records[len(records)-1])
	out["indexed"] = last["round"]
	if ledger.Uint(last["round"]) != round {
		out["warning"] = "Indexer catching up"
	}
	if len(records) >= 21 {
		first := ledger.Object(records[len(records)-21])
		a, b := ledger.Uint(first["timestamp"]), ledger.Uint(last["timestamp"])
		x, y := ledger.Uint(first["txn-counter"]), ledger.Uint(last["txn-counter"])
		if b > a && ledger.Uint(last["round"]) >= 20 && ledger.Uint(last["round"])-20 == ledger.Uint(first["round"]) {
			out["seconds"] = float64(b-a) / 20
			if last["txn-counter"] != nil && y >= x && first["txn-counter"] != nil {
				out["tps"] = float64(y-x) / float64(b-a)
			}
		}
	}
}
func (n Service) collect(ctx context.Context, out ledger.Record, records []any) {
	var blocks, tx []any
	for i := len(records) - 1; i >= 0; i-- {
		h := maps.Clone(ledger.Object(records[i]))
		delete(h, "count")
		if len(blocks) < 10 {
			blocks = append(blocks, h)
		}
		empty := false
		if i > 0 && h["txn-counter"] != nil {
			a, b := ledger.Uint(h["txn-counter"]), ledger.Uint(ledger.Object(records[i-1])["txn-counter"])
			prev := ledger.Object(records[i-1])
			current := ledger.Uint(h["round"])
			if current > 0 && current-1 == ledger.Uint(prev["round"]) && prev["txn-counter"] != nil && a >= b {
				h["count"] = ledger.Text(a - b)
				empty = a == b
			}
		}
		if len(tx) < 15 && !empty {
			v, c := n.get(ctx, "INDEXER", "/v2/blocks/"+ledger.Text(h["round"]), 3600)
			if c != 200 {
				out["degraded"] = true
				out["warning"] = "Incomplete block feed"
				break
			}
			ts := ledger.List(v["transactions"])
			for j := len(ts) - 1; j >= 0 && len(tx) < 15; j-- {
				n.signatures.Explain(ledger.Object(ts[j]))
				tx = append(tx, ts[j])
			}
		}
	}
	out["blocks"] = blocks
	out["transactions"] = tx
}

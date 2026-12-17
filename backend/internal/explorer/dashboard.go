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
		warn(out, "Online stake unavailable")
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
		warn(out, "No indexed headers")
		return out, 200
	}
	headersView := make([]ledger.BlockHeader, len(records))
	for i, raw := range records {
		header, valid := ledger.ParseHeader(ledger.Object(raw))
		if !valid {
			return nil, 502
		}
		headersView[i] = header
	}
	metrics(out, headersView, round)
	n.collect(ctx, out, headersView)
	return out, 200
}

const metricWindow = 20
const visibleBlocks = 10

func metrics(out ledger.Record, headers []ledger.BlockHeader, round uint64) {
	last := headers[len(headers)-1]
	out["indexed"] = last.Fields["round"]
	if last.Round != round {
		warn(out, "Indexer catching up")
	}
	if len(headers) <= metricWindow {
		return
	}
	first := headers[len(headers)-1-metricWindow]
	if last.Timestamp <= first.Timestamp || last.Round < metricWindow || last.Round-metricWindow != first.Round {
		return
	}
	elapsed := float64(last.Timestamp - first.Timestamp)
	out["seconds"] = elapsed / metricWindow
	if first.HasCounter && last.HasCounter && last.Counter >= first.Counter {
		out["tps"] = float64(last.Counter-first.Counter) / elapsed
	}
}

func (n Service) collect(ctx context.Context, out ledger.Record, headers []ledger.BlockHeader) {
	var blocks []any
	var rounds []string
	for i := len(headers) - 1; i >= 0; i-- {
		header := headers[i]
		var count uint64
		var known bool
		if i > 0 {
			count, known = header.CountSince(headers[i-1])
		}
		if len(blocks) < visibleBlocks {
			fields := maps.Clone(header.Fields)
			delete(fields, "count")
			if known {
				fields["count"] = ledger.Text(count)
			}
			blocks = append(blocks, fields)
		}
		if !known || count > 0 {
			rounds = append(rounds, ledger.Text(header.Round))
		}
	}
	out["blocks"] = blocks
	out["transactions"] = n.recent(ctx, out, rounds)
}

func warn(out ledger.Record, message string) {
	warnings, _ := out["warnings"].([]string)
	out["warnings"] = append(warnings, message)
	out["warning"] = message
}

const feedSize = 15

type blockResult struct {
	transactions []any
	status       int
}

// Read in bounded batches and consume in ledger order, stopping at the first gap.
func (n Service) recent(ctx context.Context, out ledger.Record, rounds []string) []any {
	var tx []any
	for len(rounds) > 0 && ctx.Err() == nil {
		batch := rounds[:min(3, len(rounds))]
		rounds = rounds[len(batch):]
		results := make([]blockResult, len(batch))
		var pending sync.WaitGroup
		for i, round := range batch {
			pending.Go(func() {
				block, status := n.get(ctx, "INDEXER", "/v2/blocks/"+round, 3600)
				results[i] = blockResult{ledger.List(block["transactions"]), status}
			})
		}
		pending.Wait()
		for _, block := range results {
			if block.status != 200 {
				out["degraded"] = true
				warn(out, "Incomplete block feed")
				return tx
			}
			for j := len(block.transactions) - 1; j >= 0; j-- {
				item := block.transactions[j]
				n.signatures.Explain(ledger.Object(item))
				tx = append(tx, item)
				if len(tx) == feedSize {
					return tx
				}
			}
		}
	}
	return tx
}

package explorer

import (
	"bussola/internal/ledger"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"sync"
	"time"
)

// Retain only complete snapshots. Never mix cached metrics with a newer feed.
func (service Service) Dashboard(ctx context.Context) (*Dashboard, error) {
	started := time.Now()
	data, err := service.dashboard(ctx)
	if ctx.Err() == context.Canceled {
		return nil, TimedOut
	}
	if ctx.Err() == context.DeadlineExceeded {
		data, err = nil, TimedOut
	}
	data, err = service.snapshot.resolve(data, err, started, time.Now())
	slog.Debug("dashboard refresh", "network", service.network, "error", err, "stale", data != nil && data.Stale, "elapsed", time.Since(started))
	return data, err
}

func (service Service) dashboard(ctx context.Context) (*Dashboard, error) {
	status, err := service.get(ctx, algod, "/v2/status", liveTTL)
	if err != nil {
		return nil, err
	}
	node, ok := ledger.ParseNodeStatus(status)
	if !ok {
		return nil, InvalidData
	}
	round := node.Round
	var supply ledger.Record
	var supplyErr error
	var pending sync.WaitGroup
	pending.Go(func() { supply, supplyErr = service.get(ctx, algod, "/v2/ledger/supply", liveTTL) })
	window := ledger.HeaderWindow{Min: round - min(round, ledger.MaxHeaders-1), Max: round, Limit: ledger.MaxHeaders}
	path := fmt.Sprintf("/v2/block-headers?min-round=%d&max-round=%d&limit=%d", window.Min, window.Max, window.Limit)
	headers, headersErr := service.get(ctx, indexer, path, liveTTL)
	pending.Wait()

	out := &Dashboard{Round: node.RoundText}
	if _, ok := ledger.CheckedUint(supply["online-money"]); supplyErr != nil || !ok {
		out.warn("Online stake unavailable")
		out.Degraded = true
	} else {
		out.Stake = new(ledger.Text(supply["online-money"]))
	}
	if headersErr != nil {
		out.Degraded = true
		out.warn("No indexed headers")
		return out, nil
	}
	headersView, valid := window.Parse(headers)
	if !valid {
		return nil, InvalidData
	}
	if len(headersView) == 0 {
		out.warn("No indexed headers")
		return out, nil
	}
	last := headersView[len(headersView)-1]
	out.Indexed = ledger.Text(last.Fields["round"])
	if last.Round != round {
		out.warn("Indexer catching up")
	}
	if last.Round == round && uint64(len(headersView)) != window.Max-window.Min+1 {
		out.Degraded = true
		out.warn("Incomplete header window")
	}
	out.Metrics = service.metrics.calculate(headersView)
	service.collect(ctx, out, headersView)
	return out, nil
}

const visibleBlocks = 10

func (service Service) collect(ctx context.Context, out *Dashboard, headers []ledger.BlockHeader) {
	blocks := make([]any, 0, min(len(headers), visibleBlocks))
	rounds := make([]string, 0, len(headers))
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
	out.Blocks = blocks
	out.Transactions = service.recent(ctx, out, rounds)
}

func (out *Dashboard) warn(message string) {
	out.Warnings = append(out.Warnings, message)
	out.Warning = message
}

const feedSize = 15

type blockResult struct {
	transactions []any
	err          error
}

// Retain only the tail that can contribute to the feed. Decode independent
// copies for concurrent dashboard callers and coalesce overlapping reads.
func (service Service) activityBlock(ctx context.Context, round string) blockResult {
	var rows []any
	data, status := service.activity.Get(ctx, round, time.Minute, func() ([]byte, int) {
		block, err := service.get(ctx, indexer, "/v2/blocks/"+round, blockTTL)
		if err != nil {
			return nil, 502
		}
		all := ledger.List(block["transactions"])
		rows = all[max(0, len(all)-feedSize):]
		if len(all) > feedSize {
			rows = append([]any(nil), rows...)
		}
		for _, item := range rows {
			service.signatures.Explain(ledger.Object(item))
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			return nil, 502
		}
		return raw, 200
	})
	if status == 200 && rows == nil && json.Unmarshal(data, &rows) != nil {
		return blockResult{err: InvalidData}
	}
	return blockResult{rows, providerError(status)}
}

// Read in bounded batches and consume in ledger order, stopping at the first gap.
func (service Service) recent(ctx context.Context, out *Dashboard, rounds []string) []any {
	var tx []any
	if len(rounds) > 0 {
		tx = make([]any, 0, feedSize)
	}
	for len(rounds) > 0 && ctx.Err() == nil {
		batch := rounds[:min(3, len(rounds))]
		rounds = rounds[len(batch):]
		results := make([]blockResult, len(batch))
		var pending sync.WaitGroup
		for i, round := range batch {
			pending.Go(func() {
				results[i] = service.activityBlock(ctx, round)
			})
		}
		pending.Wait()
		for _, block := range results {
			if block.err != nil {
				out.Degraded = true
				out.warn("Incomplete block feed")
				return tx
			}
			for j := len(block.transactions) - 1; j >= 0; j-- {
				tx = append(tx, block.transactions[j])
				if len(tx) == feedSize {
					return tx
				}
			}
		}
	}
	return tx
}

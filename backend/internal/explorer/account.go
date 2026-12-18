package explorer

import (
	"bussola/internal/ledger"
	"context"
	"net/url"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
)

var filterPattern = regexp.MustCompile("^(pay|axfer|appl|acfg|keyreg|afrz|hb|stpf)$")

// AccountPage keeps provider cursors opaque and separate from transaction filters.
type AccountPage struct{ Cursor, TransactionType string }

func (page AccountPage) query() url.Values {
	params := url.Values{"limit": {"25"}}
	if page.TransactionType != "" {
		params.Set("tx-type", page.TransactionType)
	}
	if page.Cursor != "" {
		params.Set("next", page.Cursor)
	}
	return params
}

func (service Service) account(ctx context.Context, id, path string, q Lookup) (ledger.Record, error) {
	if q.Collection == "created-apps" {
		q.Collection = "created-applications"
	}
	if q.Type != "" && q.Collection != "transactions" {
		return nil, InvalidRequest
	}
	if !ledger.Identifier(id, true) {
		return nil, InvalidRequest
	}
	if q.Collection == "" {
		return service.get(ctx, algod, path+"?exclude=all", historyTTL)
	}
	switch q.Collection {
	case "assets", "created-assets", "created-applications", "transactions":
	default:
		return nil, NotFound
	}
	if q.Type != "" && !filterPattern.MatchString(q.Type) {
		return nil, InvalidRequest
	}
	params := AccountPage{Cursor: q.Cursor, TransactionType: q.Type}.query()
	path += "/" + q.Collection + "?" + params.Encode()
	if q.Collection == "transactions" {
		return service.transactions(ctx, path, historyTTL)
	}
	v, err := service.get(ctx, indexer, path, historyTTL)
	if err == nil && q.Collection == "assets" {
		budget := 1500 * time.Millisecond
		if deadline, ok := ctx.Deadline(); ok {
			budget = min(budget, time.Until(deadline)/2)
		}
		optional, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		service.enrich(optional, ledger.List(v["assets"]))
		if ctx.Err() != nil {
			return nil, TimedOut
		}
	}
	return v, err
}

func (service Service) enrich(ctx context.Context, holdings []any) {
	groups := make(map[string][]ledger.Record, len(holdings))
	for _, raw := range holdings {
		h := ledger.Object(raw)
		delete(h, "params")
		if _, ok := ledger.CheckedUint(h["asset-id"]); ok {
			id := ledger.Text(h["asset-id"])
			groups[id] = append(groups[id], h)
		}
	}
	if len(groups) == 0 || time.Now().UnixNano() < service.metadataRetry.Load() {
		return
	}
	// A fixed set of workers shares a network-wide optional work budget.
	// Reserve no workers for subsequent pages when the pool is already full.
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	var next atomic.Int32
	var wg sync.WaitGroup
	for range min(len(ids), cap(service.metadataSlots)) {
		select {
		case service.metadataSlots <- struct{}{}:
		default:
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-service.metadataSlots }()
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= len(ids) || i >= cap(service.metadataSlots) && time.Now().UnixNano() < service.metadataRetry.Load() {
					return
				}
				id := ids[i]
				asset, err := service.get(ctx, indexer, "/v2/assets/"+id, metadataTTL)
				if ctx.Err() == nil && (err != nil && err != InvalidRequest && err != NotFound) {
					service.metadataRetry.Store(time.Now().Add(liveTTL).UnixNano())
				}
				if err != nil {
					continue
				}
				for _, holding := range groups[id] {
					holding["params"] = ledger.Object(asset["asset"])["params"]
				}
			}
		})
	}
	wg.Wait()
}

package explorer

import (
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"context"
	"net/url"
	"regexp"
	"sync"
	"time"
)

var filterPattern = regexp.MustCompile("^(pay|axfer|appl|acfg|keyreg|afrz)$")

func (n Service) account(ctx context.Context, id, path string, q Lookup) (ledger.Record, int) {
	if q.Collection == "created-apps" {
		q.Collection = "created-applications"
	}
	if !decoder.Valid(id, true) {
		return nil, 400
	}
	if q.Collection == "" {
		return n.get(ctx, "ALGOD", path+"?exclude=all", 15)
	}
	switch q.Collection {
	case "assets", "created-assets", "created-applications", "transactions":
	default:
		return nil, 404
	}
	params := url.Values{"limit": {"25"}}
	if t := q.Type; t != "" {
		if !filterPattern.MatchString(t) {
			return nil, 400
		}
		params.Set("tx-type", t)
	}
	if t := q.Cursor; t != "" {
		params.Set("next", t)
	}
	path += "/" + q.Collection + "?" + params.Encode()
	if q.Collection == "transactions" {
		return n.transactions(ctx, path, 15)
	}
	v, c := n.get(ctx, "INDEXER", path, 15)
	if c == 200 && q.Collection == "assets" {
		budget := 1500 * time.Millisecond
		if deadline, ok := ctx.Deadline(); ok {
			budget = min(budget, time.Until(deadline)/2)
		}
		optional, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		n.enrich(optional, ledger.List(v["assets"]))
		if ctx.Err() != nil {
			return nil, 504
		}
	}
	return v, c
}

func (n Service) enrich(ctx context.Context, holdings []any) {
	groups := map[string][]ledger.Record{}
	for _, raw := range holdings {
		h := ledger.Object(raw)
		if _, ok := ledger.CheckedUint(h["asset-id"]); ok {
			id := ledger.Text(h["asset-id"])
			groups[id] = append(groups[id], h)
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for id, group := range groups {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Go(func() {
			defer func() { <-slots }()
			asset, _ := n.get(ctx, "INDEXER", "/v2/assets/"+id, 60)
			for _, h := range group {
				h["params"] = ledger.Object(asset["asset"])["params"]
			}
		})
	}
	wg.Wait()
}

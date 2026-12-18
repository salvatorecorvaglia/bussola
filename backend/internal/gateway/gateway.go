package gateway

import (
	"bussola/internal/cache"
	"bussola/internal/config"
	"bussola/internal/ledger"
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

type Gateway struct {
	client   *http.Client
	slots    map[string]chan struct{}
	store    *cache.Store
	breakers sync.Map
	networks map[string]map[string]config.Endpoint
}

func New(cfg config.Config, transport http.RoundTripper) *Gateway {
	limit := cfg.ProviderConcurrency
	if limit == 0 {
		limit = 8
	}
	slots := map[string]chan struct{}{}
	for _, network := range cfg.Networks {
		for _, ep := range network {
			for _, url := range []string{ep.URL, ep.FallbackURL} {
				if url != "" {
					slots[url] = make(chan struct{}, limit)
				}
			}
		}
	}
	return &Gateway{slots: slots, networks: cfg.Networks, store: cache.New(), client: &http.Client{Transport: transport, Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (g *Gateway) Get(ctx context.Context, network, kind, path string, ttl time.Duration) (ledger.Record, int) {
	endpoint := g.networks[network][kind]
	if endpoint.URL == "" {
		return nil, 503
	}
	var fresh ledger.Record
	loaded := false
	data, status := g.store.Get(ctx, network+":"+kind+":"+path, ttl, func() ([]byte, int) {
		loaded = true
		body, record, code := g.load(ctx, network, kind, path, endpoint)
		fresh = record
		return body, code
	})
	slog.Debug("gateway lookup", "network", network, "service", kind, "loaded", loaded, "status", status)
	if status != 200 {
		return nil, status
	}
	if fresh != nil {
		return fresh, 200
	}
	// Decode per caller so enrichment never mutates cached records.
	return decode(data), 200
}

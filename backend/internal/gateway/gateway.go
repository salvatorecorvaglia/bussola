package gateway

import (
	"bussola/internal/cache"
	"bussola/internal/config"
	"bussola/internal/ledger"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

func normalize(x any) any {
	switch v := x.(type) {
	case json.Number:
		return v.String()
	case ledger.Record:
		for k, a := range v {
			v[k] = normalize(a)
		}
	case []any:
		for i, a := range v {
			v[i] = normalize(a)
		}
	}
	return x
}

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

func (g *Gateway) Get(ctx context.Context, network, kind, path string, ttl int) (ledger.Record, int) {
	endpoint := g.networks[network][kind]
	if endpoint.URL == "" {
		return nil, 503
	}
	var fresh ledger.Record
	loaded := false
	data, status := g.store.Get(ctx, network+":"+kind+":"+path, time.Duration(ttl)*time.Second, func() ([]byte, int) {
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
func decode(data []byte) ledger.Record {
	var out ledger.Record
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&out) != nil || out == nil || d.Decode(new(any)) != io.EOF {
		return nil
	}
	normalize(out)
	return out
}

func (g *Gateway) fetch(ctx context.Context, kind, u, token string) ([]byte, int, time.Duration) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, 502, 0
	}
	if token != "" {
		h := "X-Algo-API-Token"
		if kind == "INDEXER" {
			h = "X-Indexer-API-Token"
		}
		req.Header.Set(h, token)
	}
	res, err := g.client.Do(req)
	if err != nil {
		return nil, 502, 0
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 429:
		return nil, 429, retryDelay(res.Header.Get("Retry-After"), time.Now())
	case 400, 404, 401, 403:
		return nil, res.StatusCode, 0
	default:
		return nil, 502, 0
	}
	const limit = 16 << 20
	if res.ContentLength > limit {
		return nil, 502, 0
	}
	reader := io.LimitReader(res.Body, limit+1)
	var b []byte
	if res.ContentLength <= bytes.MinRead {
		b, err = io.ReadAll(reader)
	} else {
		var body bytes.Buffer
		// Leave space for the EOF probe and bound speculative allocation.
		body.Grow(int(min(res.ContentLength, 1<<20)) + bytes.MinRead)
		_, err = body.ReadFrom(reader)
		b = body.Bytes()
	}
	if err != nil || len(b) > limit {
		return nil, 502, 0
	}

	return b, 200, 0
}

func (g *Gateway) load(ctx context.Context, network, kind, path string, endpoint config.Endpoint) ([]byte, ledger.Record, int) {
	var fresh ledger.Record
	last := 503
	for _, provider := range []struct{ url, token string }{{endpoint.URL, endpoint.Token}, {endpoint.FallbackURL, endpoint.FallbackToken}} {
		if ctx.Err() != nil {
			return nil, nil, 504
		}
		if provider.url == "" {
			continue
		}
		value, _ := g.breakers.LoadOrStore(network+":"+kind+":"+provider.url, &breaker{})
		circuit := value.(*breaker)
		generation, ok := circuit.allow(time.Now())
		if !ok {
			continue
		}
		budget := 7 * time.Second
		if deadline, ok := ctx.Deadline(); ok && provider.url == endpoint.URL && endpoint.FallbackURL != "" {
			budget = min(budget, time.Until(deadline)/2)
		}
		attempt, cancel := context.WithTimeout(ctx, budget)
		slots := g.slots[provider.url]
		select {
		case slots <- struct{}{}:
		case <-attempt.Done():
			cancel()
			circuit.finish(generation, time.Now(), 504, 0, true)
			last = 504
			continue
		}
		started := time.Now()
		body, code, delay := g.fetch(attempt, kind, provider.url+path, provider.token)
		if code == 200 {
			fresh, code = validatedRecord(kind, path, body)
		}
		if attempt.Err() != nil {
			code = 504
		}
		cancel()
		<-slots
		if code >= 500 || code == 429 {
			slog.Warn("upstream request failed", "network", network, "service", kind, "status", code, "elapsed", time.Since(started), "retry_after", min(time.Minute, delay), "fallback", provider.url != endpoint.URL)
		} else {
			slog.Debug("provider response", "network", network, "service", kind, "status", code, "elapsed", time.Since(started))
		}
		circuit.finish(generation, time.Now(), code, delay, ctx.Err() != nil)
		switch code {
		case 200, 400, 404:
			return body, fresh, code
		case 401, 403:
			return nil, nil, 502
		}
		last = code
	}
	return nil, nil, last
}

func validatedRecord(kind, path string, body []byte) (ledger.Record, int) {
	record := decode(body)
	if kind == "NFD" && record != nil {
		return record, ledger.Resolution(strings.TrimPrefix(path, "/nfd/"), record, time.Now())
	}
	if record == nil || !ledger.Valid(path, record) {
		return nil, 502
	}
	return record, 200
}

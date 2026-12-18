package gateway

import (
	"bussola/internal/config"
	"bussola/internal/ledger"
	"context"
	"log/slog"
	"time"
)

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

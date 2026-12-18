package gateway

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"
)

func (g *Gateway) fetch(ctx context.Context, kind, endpoint, token string) ([]byte, int, time.Duration) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
		body.Grow(int(min(res.ContentLength, 2<<20)) + bytes.MinRead)
		_, err = body.ReadFrom(reader)
		b = body.Bytes()
	}
	if err != nil || len(b) > limit {
		return nil, 502, 0
	}

	return b, 200, 0
}

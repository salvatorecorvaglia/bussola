package api

import (
	"bussola/internal/decoder"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

//go:embed openapi.json
var contract []byte

type API struct {
	services map[string]explorer.Service
	localNFD bool
	limits   *limiter
	streams  map[string]*hub
}

func New(services map[string]explorer.Service, localNFD bool, rate int) http.Handler {
	streams := make(map[string]*hub)
	for name, service := range services {
		streams[name] = newHub(service.Dashboard)
	}
	return API{services, localNFD, newLimiter(rate), streams}
}

func (api API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method := "GET"
	if r.URL.Path == "/api/v1/abi/decode" {
		method = "POST"
	}
	if r.Method != method {
		w.Header().Set("Allow", method)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(405)
		json.NewEncoder(w).Encode(ledger.Record{"code": 405, "error": http.StatusText(405)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	var v ledger.Record
	var c int
	if r.URL.Path != "/api/v1/health" && !api.limits.allow(r.RemoteAddr, time.Now()) {
		slog.Debug("request throttled")
		c = 429
		w.Header().Set("Retry-After", "1")
	} else {
		if r.URL.Path == "/api/v1/dashboard/stream" {
			name := r.URL.Query().Get("network")
			if name == "" {
				name = "mainnet"
			}
			if stream := api.streams[name]; stream != nil {
				slog.Debug("stream opened", "network", name)
				defer slog.Debug("stream closed", "network", name)
				stream.serve(w, r)
				return
			}
		}
		if r.URL.Path == "/api/v1/openapi.json" {
			w.Header().Set("Content-Type", "application/json")
			w.Write(contract)
			return
		}
		v, c = api.route(r.WithContext(ctx))
	}
	if v["stale"] == true {
		w.Header().Set("X-Bussola-Stale", "true")
	}
	if c != 200 {
		v = ledger.Record{"code": c, "error": http.StatusText(c)}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	json.NewEncoder(w).Encode(v)
}

func (api API) route(r *http.Request) (ledger.Record, int) {
	if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
		return nil, 404
	}
	p := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/")
	if len(p) > 2 && p[0] != "accounts" || len(p) > 3 {
		return nil, 404
	}
	q := r.URL.Query()
	if len(p) == 1 && p[0] == "health" {
		return ledger.Record{"ok": true}, 200
	}
	if len(p) == 1 && p[0] == "networks" {
		names := []string{}
		for _, name := range []string{"mainnet", "testnet", "localnet"} {
			if _, ok := api.services[name]; ok {
				names = append(names, name)
			}
		}
		return ledger.Record{"networks": names, "localNFD": api.localNFD}, 200
	}
	if p[0] == "abi" {
		if len(p) != 2 || p[1] != "decode" {
			return nil, 404
		}
		var in struct {
			Signature string
			Args      []string
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil || len(body) > 16384 || json.Unmarshal(body, &in) != nil {
			return nil, 400
		}
		return decoder.Decode(in.Signature, in.Args)
	}
	name := q.Get("network")
	if name == "" {
		name = "mainnet"
	}
	n, ok := api.services[name]
	if !ok {
		return nil, 400
	}
	if len(p) == 1 && p[0] == "ready" {
		return n.Ready(r.Context())
	}
	if len(p) == 1 && p[0] == "dashboard" {
		return n.Dashboard(r.Context())
	}
	if len(p) < 2 {
		return nil, 404
	}

	lookup := explorer.Lookup{Resource: p[0], ID: p[1], Type: q.Get("type"), Cursor: q.Get("next")}
	if len(p) == 3 {
		if p[2] == "" {
			return nil, 404
		}
		lookup.Collection = p[2]
	}
	return n.Lookup(r.Context(), lookup)
}

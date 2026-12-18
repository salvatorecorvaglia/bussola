package api

import (
	"bussola/internal/cache"
	"bussola/internal/decoder"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

//go:embed openapi.json
var contract []byte

type API struct {
	services map[string]explorer.Service
	limits   *limiter
	trusted  []netip.Prefix
	blocks   *cache.Store
	streams  map[string]*hub
}

func New(services map[string]explorer.Service, rate int) http.Handler {
	return WithPeers(services, rate, 512, nil)
}
func WithPeers(services map[string]explorer.Service, rate, limit int, trusted []netip.Prefix) http.Handler {
	streams := make(map[string]*hub)
	for name, service := range services {
		streams[name] = newHub(sharedDashboard(service))
		if limit > 0 {
			streams[name].limit = limit
		}
	}
	api := API{services, newLimiter(rate), trusted, cache.WithBudget(8 << 20), streams}
	routes := http.NewServeMux()
	routes.HandleFunc("/api/v1/health", func(w http.ResponseWriter, _ *http.Request) { respond(w, healthResponse{true}, 200) })
	routes.HandleFunc("/api/v1/networks", api.networks)
	routes.HandleFunc("/api/v1/abi/decode", decodeABI)
	routes.HandleFunc("/api/v1/openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(contract)
	})
	routes.HandleFunc("/api/v1/dashboard/stream", api.stream)
	routes.HandleFunc("/api/v1/ready", api.lookup)
	routes.HandleFunc("/api/v1/dashboard", api.lookup)
	for _, resource := range []string{"accounts", "assets", "applications", "blocks", "transactions", "groups", "nfd"} {
		routes.HandleFunc("/api/v1/"+resource+"/{id}", func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("resource", resource); api.lookup(w, r) })
	}
	routes.HandleFunc("/api/v1/accounts/{id}/{collection}", func(w http.ResponseWriter, r *http.Request) { r.SetPathValue("resource", "accounts"); api.lookup(w, r) })
	routes.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { respond(w, nil, 404) })
	return api.middleware(routes)
}
func (api API) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		method := "GET"
		if r.URL.Path == "/api/v1/abi/decode" {
			method = "POST"
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			respond(w, nil, 405)
			return
		}
		if r.URL.Path != "/api/v1/health" && !api.limits.allow(api.peer(r), time.Now()) {
			respond(w, nil, 429)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (api API) peer(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	for _, prefix := range api.trusted {
		if prefix.Contains(ip.Unmap()) {
			if client, err := netip.ParseAddr(r.Header.Get("X-Real-IP")); err == nil && client.Zone() == "" {
				return client.Unmap().String()
			}
		}
	}
	return ip.Unmap().String()
}

type healthResponse struct {
	OK bool `json:"ok"`
}
type networksResponse struct {
	Networks []string `json:"networks"`
}
type errorResponse struct {
	Code  int    `json:"code"`
	Error string `json:"error"`
}

func respond(w http.ResponseWriter, v any, c int) {
	if c == 429 || c == 503 {
		w.Header().Set("Retry-After", "1")
	}
	if dashboard, ok := v.(*explorer.Dashboard); ok && dashboard != nil && dashboard.Stale {
		w.Header().Set("X-Bussola-Stale", "true")
	}
	var body any = v
	if c != 200 {
		message := http.StatusText(c)
		record, _ := v.(ledger.Record)
		if detail, ok := record["error"].(string); ok {
			message = detail
		}
		body = errorResponse{c, message}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	json.NewEncoder(w).Encode(body)
}

// Cache only validated, enriched block bytes. The ledger maps never escape to another caller.
func (api API) block(ctx context.Context, w http.ResponseWriter, service explorer.Service, network string, q explorer.Lookup) {
	if n, err := strconv.ParseUint(q.ID, 10, 64); err == nil {
		q.ID = strconv.FormatUint(n, 10)
	}
	body, status := api.blocks.Get(ctx, network+":"+q.ID, time.Minute, func() ([]byte, int) {
		block, err := service.Lookup(ctx, q)
		if err != nil {
			return nil, Status(err)
		}
		data, err := json.Marshal(block)
		if err != nil {
			return nil, 502
		}
		return append(data, '\n'), 200
	})
	if status != 200 {
		respond(w, nil, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(body)
}

func (api API) networks(w http.ResponseWriter, _ *http.Request) {
	names := []string{}
	for _, name := range []string{"mainnet", "testnet"} {
		if _, ok := api.services[name]; ok {
			names = append(names, name)
		}
	}
	respond(w, networksResponse{names}, 200)
}
func decodeABI(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Signature string
		Args      []string
	}
	const maxBody = 16384
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody || json.Unmarshal(body, &in) != nil {
		respond(w, nil, 400)
		return
	}
	result, err := decoder.Decode(in.Signature, in.Args)
	if err != nil {
		respond(w, ledger.Record{"error": "Unsupported ARC-4 signature or argument mismatch"}, 400)
		return
	}
	respond(w, result, 200)
}
func network(r *http.Request) string {
	if name := r.URL.Query().Get("network"); name != "" {
		return name
	}
	return "mainnet"
}
func (api API) stream(w http.ResponseWriter, r *http.Request) {
	name := network(r)
	stream := api.streams[name]
	if stream == nil {
		respond(w, ledger.Record{"error": "Unknown network"}, 400)
		return
	}
	slog.Debug("stream opened", "network", name)
	defer slog.Debug("stream closed", "network", name)
	stream.serve(w, r, api.peer(r))
}
func (api API) lookup(w http.ResponseWriter, r *http.Request) {
	service, ok := api.services[network(r)]
	if !ok {
		respond(w, ledger.Record{"error": "Unknown network"}, 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var record any
	var err error
	switch r.URL.Path {
	case "/api/v1/ready":
		record, err = service.Ready(ctx)
	case "/api/v1/dashboard":
		record, err = api.streams[network(r)].poll(ctx)
	default:
		if !admit(ctx) {
			respond(w, nil, 503)
			return
		}
		defer release()
		q := r.URL.Query()
		lookup := explorer.Lookup{Resource: r.PathValue("resource"), ID: r.PathValue("id"), Collection: r.PathValue("collection"), Type: q.Get("type"), Cursor: q.Get("next")}
		if lookup.Resource == "accounts" && lookup.Collection != "transactions" && q.Has("type") {
			respond(w, ledger.Record{"error": "Transaction filters require account history"}, 400)
			return
		}
		if lookup.Resource == "blocks" && len(lookup.ID) <= 20 && len(lookup.Cursor) <= ledger.MaxCursor {
			api.block(ctx, w, service, network(r), lookup)
			return
		}
		record, err = service.Lookup(ctx, lookup)
	}
	respond(w, record, Status(err))
}

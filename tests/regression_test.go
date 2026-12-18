package main

import (
	"bussola/internal/api"
	"bussola/internal/cache"
	"bussola/internal/config"
	"bussola/internal/decoder"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestInvalidThenCorrected(t *testing.T) {
	group := strings.Repeat("A", 43)
	for _, tc := range []struct{ path, kind, bad, good string }{
		{"/groups/" + group, "INDEXER", "wrong", group + "="},
		{"/nfd/alice.algo", "NFD", "bob.algo", "alice.algo"},
	} {
		calls := 0
		h := handler(config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {tc.kind: {URL: "https://fixture.invalid"}}}}, providerFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			value := tc.good
			if calls == 1 {
				value = tc.bad
			}
			payload := fmt.Sprintf(`{"transactions":[{"id":"%s","tx-type":"pay","sender":"%s","group":"%s"}]}`, strings.Repeat("A", 52), zeroAddress, value)
			if tc.kind == "NFD" {
				payload = fmt.Sprintf(`{"name":"%s","state":"owned","expired":false,"depositAccount":"%s"}`, value, zeroAddress)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
		}))
		for _, want := range []int{502, 200, 200} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+tc.path, nil))
			if w.Code != want {
				t.Fatal(tc.path, w.Code, w.Body)
			}
		}
		if calls != 2 {
			t.Fatal("provider calls", calls)
		}
	}
}
func TestProviderValidation(t *testing.T) {
	for _, tc := range []struct {
		expiry any
		want   int
	}{{nil, 502}, {"xxx", 502}, {"2000-01-01T00:00:00Z", 404}, {"2100-01-01T00:00:00Z", 200}} {
		r := ledger.Record{"name": "a.algo", "state": "owned", "depositAccount": zeroAddress}
		if tc.expiry != nil {
			r["timeExpires"] = tc.expiry
		}
		if got := ledger.Resolution("a.algo", r, time.Unix(1700000000, 0)); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	for _, raw := range []string{`"created-application-index":"-1"`, `"created-asset-index":"18446744073709551616"`, `"abi":{}`, `"abi":{"signature":"test","values":[5]}`, `"fee":false`, `"payment-transaction":true`, `"payment-transaction":{"receiver":42}`, `"asset-transfer-transaction":{"asset-id":"x"}`, `"application-transaction":{"application-args":1}`, `"application-transaction":{"application-args":[1]}`, `"inner-txns":[{"tx-type":"pay","sender":"` + zeroAddress + `","id":"!"}]`} {
		var tx ledger.Record
		if err := json.Unmarshal([]byte("{"+raw+"}"), &tx); err != nil {
			t.Fatal(err)
		}
		tx["id"] = strings.Repeat("A", 52)
		tx["tx-type"] = "pay"
		tx["sender"] = zeroAddress
		if ledger.Valid("/v2/transactions", ledger.Record{"transactions": []any{tx}}) {
			t.Error(raw)
		}
	}
}
func TestLimitsAndTrust(t *testing.T) {
	cleanConfig(t)
	for _, key := range []string{"TRUSTED_PROXIES", "SSE_PER_PEER", "MAINNET_ALGOD_URL"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "invalid")
			if key == "MAINNET_ALGOD_URL" {
				t.Setenv(key, "http://remote.invalid")
				t.Setenv("MAINNET_ALGOD_TOKEN", "secret")
			}
			if _, err := config.Load(); err == nil {
				t.Fatal(key)
			}
		})
	}
	t.Setenv("TRUSTED_PROXIES", "192.0.2.0/24")
	t.Setenv("MAINNET_ALGOD_URL", "http://127.0.0.1:8081")
	t.Setenv("MAINNET_ALGOD_TOKEN", "local")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	h := api.WithPeers(nil, 1, 1, cfg.TrustedProxies)
	for _, tc := range []struct {
		peer, client string
		code         int
	}{{"192.0.2.1:1", "1.1.1.1", 200}, {"192.0.2.1:1", "1.1.1.2", 200}, {"192.0.2.1:1", "invalid", 200}, {"127.0.0.1", "1.1.1.3", 200}, {"127.0.0.1", "1.1.1.4", 429}, {"unknown", "", 200}} {
		r := httptest.NewRequest("GET", "/api/v1/networks", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Real-IP", tc.client)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
	svc := dashboardService(func(context.Context, string) (ledger.Record, int) { return nil, 404 })
	for _, q := range []explorer.Lookup{{Resource: "groups", ID: strings.Repeat("A", 42) + "B"}, {Resource: "blocks", ID: strings.Repeat("0", 21)}, {Resource: "accounts", ID: zeroAddress, Collection: "assets", Cursor: strings.Repeat("x", 2049)}} {
		if _, code := lookupStatus(svc.Lookup(t.Context(), q)); code != 400 {
			t.Fatal(q.Resource, code)
		}
	}
	if _, code := lookupStatus(svc.Lookup(t.Context(), explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets", Cursor: strings.Repeat("x", 2048)})); code != 404 {
		t.Fatal(code)
	}
	if _, code := cache.New().Get(t.Context(), strings.Repeat("x", 8193), time.Minute, nil); code != 400 {
		t.Fatal(code)
	}
}
func TestPeerStreamLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := dashboardService(func(ctx context.Context, _ string) (ledger.Record, int) { <-ctx.Done(); return nil, 504 })
		h := api.WithPeers(map[string]explorer.Service{"mainnet": svc}, 30, 1, []netip.Prefix{})
		stop := openStream(t, h, newRecorder(), streamPath)
		defer stop()
		synctest.Wait()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", streamPath, nil))
		if w.Code != 503 || w.Header().Get("Retry-After") == "" {
			t.Fatal(w.Code)
		}
	})
}
func TestPartialDashboard(t *testing.T) {
	f := newFeed(15, 13)
	f.headers = f.headers[:12]
	s := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		if path == "/v2/ledger/supply" || path == "/v2/blocks/14" {
			return nil, 503
		}
		return f.read(path)
	})
	d, status := wireResult(s.Dashboard(t.Context()))
	if status != 200 || len(d["warnings"].([]any)) != 3 || len(ledger.List(d["blocks"])) != 10 {
		t.Fatal(d)
	}
}
func TestOptionalMetadataBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if strings.HasPrefix(path, "/v2/assets/") {
				<-ctx.Done()
				return nil, 504
			}
			return ledger.Record{"assets": []any{ledger.Record{"asset-id": "5", "amount": "2"}}}, 200
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		d, c := lookupStatus(svc.Lookup(ctx, explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets"}))
		if c != 200 || ctx.Err() != nil || len(ledger.List(d["assets"])) != 1 {
			t.Fatal(c, d)
		}
	})
}
func FuzzInput(f *testing.F) {
	f.Add("0", "{}")
	f.Add("18446744073709551615", "[]")
	f.Fuzz(func(t *testing.T, id, data string) {
		ledger.Identifier(id, true)
		if n, ok := ledger.CheckedUint(id); ok {
			if got, valid := ledger.CheckedUint(ledger.Text(n)); !valid || got != n {
				t.Fatal("unsigned integer round trip")
			}
		}
		decoder.Decode(id, []string{data})
		var r ledger.Record
		if json.Unmarshal([]byte(data), &r) == nil {
			ledger.Valid("/v2/transactions", r)
		}
	})
}
func TestRuntimeContract(t *testing.T) {
	ep := config.Endpoint{URL: "https://fixture.invalid"}
	cfg := config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": ep, "ALGOD": ep}, "testnet": {"INDEXER": ep, "ALGOD": ep}}}
	txid, group := strings.Repeat("A", 52), strings.Repeat("A", 43)
	account := "/accounts/" + zeroAddress
	tx := `{"id":"` + txid + `","sender":"` + zeroAddress + `","tx-type":"appl","created-application-index":101,"application-transaction":{"application-id":0},"group":"` + group + `=","intra-round-offset":0,"inner-txns":[{"sender":"` + zeroAddress + `","tx-type":"acfg","created-asset-index":102}]}`
	payloads := map[string]string{
		"/v2/status": `{"last-round":5,"catchup-time":0}`, "/health": `{"round":5,"is-migrating":false,"db-available":true}`,
		"/v2/ledger/supply": `{"online-money":123}`, "/v2/block-headers": `{"blocks":[{"round":5,"timestamp":60}]}`,
		"/v2/blocks/5":             `{"round":5,"timestamp":60,"transactions":[` + tx + `]}`,
		"/v2/transactions/" + txid: `{"transaction":` + tx + `}`, "/v2/transactions": `{"transactions":[` + tx + `]}`,
		"/v2/assets/1":                      `{"asset":{"index":1,"params":{"creator":"` + zeroAddress + `","total":10,"decimals":2}}}`,
		"/v2/applications/1":                `{"application":{"id":1,"params":{"creator":"` + zeroAddress + `"}}}`,
		"/nfd/a.algo":                       `{"name":"a.algo","state":"owned","expired":false,"depositAccount":"` + zeroAddress + `"}`,
		"/v2" + account:                     `{"address":"` + zeroAddress + `","amount":42}`,
		"/v2" + account + "/transactions":   `{"transactions":[` + tx + `],"next-token":"page2"}`,
		"/v2" + account + "/created-assets": `{"assets":[]}`, "/v2" + account + "/assets": `{"assets":[{"asset-id":1,"amount":42}]}`,
		"/v2" + account + "/created-applications": `{"applications":null}`,
	}
	cfg.Networks["mainnet"]["NFD"] = ep
	h := handler(cfg, providerFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payloads[r.URL.Path]))}, nil
	}))
	results := map[string]json.RawMessage{}
	for _, path := range []string{"/health", "/ready", "/networks", "/dashboard?network=testnet", "/blocks/5", "/blocks/bad", "/assets/1", "/applications/1", "/transactions/" + txid, "/groups/" + group, "/nfd/a.algo", "/abi/decode", account, account + "/transactions?type=hb", account + "/assets", account + "/created-assets", account + "/created-apps", account + "/created-applications", account + "/assets?type=pay"} {
		w := httptest.NewRecorder()
		method, body := "GET", ""
		if path == "/abi/decode" {
			method, body = "POST", `{"signature":"flag(bool)void","args":["wa0Rlw==","gA=="]}`
		}
		h.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body)))
		want := 200
		if path == "/blocks/bad" || strings.HasSuffix(path, "assets?type=pay") {
			want = 400
		}
		if w.Code != want || !json.Valid(w.Body.Bytes()) {
			t.Fatal(path, w.Code, w.Body)
		}
		results[path] = w.Body.Bytes()
	}
	for _, path := range []string{"/dashboard/stream", "/dashboard/stream?view=compact"} {
		w := newRecorder()
		stop := openStream(t, h, w, "/api/v1"+path)
		deadline := time.Now().Add(3 * time.Second)
		for !strings.Contains(w.snapshot(), "data: ") && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		stop()
		_, raw, ok := strings.Cut(w.snapshot(), "data: ")
		if !ok || !strings.Contains(raw, `"round":"5"`) || strings.Contains(raw, "inner-txns") != (path == "/dashboard/stream") {
			t.Fatal(path, w.snapshot())
		}
		results[path] = json.RawMessage(strings.TrimSpace(raw))
	}
	if file := os.Getenv("BUSSOLA_CONTRACT_OUTPUT"); file != "" {
		data, err := json.Marshal(results)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func TestCollectionSchemas(t *testing.T) {
	for _, path := range []string{"transactions", "created-assets", "created-applications"} {
		record := ledger.Record{"transactions": []any{}, "assets": []any{}, "applications": []any{}}
		if !ledger.Valid("/v2/accounts/"+zeroAddress+"/"+path, record) {
			t.Fatal(path)
		}
	}
	if !ledger.Valid("/v2/block-headers", ledger.Record{"block-headers": []any{}}) || ledger.Valid("/nfd/a.algo", ledger.Record{}) || !ledger.Valid("/health", ledger.Record{"round": "1"}) {
		t.Fatal("provider schema")
	}
}

func TestValidABIResult(t *testing.T) {
	for _, values := range []any{nil, []any{"true"}} {
		tx := ledger.Record{"id": strings.Repeat("A", 52), "sender": zeroAddress, "tx-type": "appl", "abi": ledger.Record{"signature": "flag(bool)void", "values": values}}
		if !ledger.Valid("/v2/transactions", ledger.Record{"transactions": []any{tx}}) {
			t.Fatal(values)
		}
	}
}

func TestSequenceAndChecksum(t *testing.T) {
	for _, seq := range [][]string{{"1", "2", "2", "4"}, {"1", "3", "2", "4"}, {"0", "1"}, {"2", "5"}} {
		var rows []any
		for _, round := range seq {
			rows = append(rows, ledger.Record{"round": round, "timestamp": "1"})
		}
		if ledger.Valid("/v2/block-headers?min-round=1&max-round=4&limit=4", ledger.Record{"blocks": rows}) {
			t.Error(seq)
		}
	}
	if ledger.Header(ledger.Record{"round": "1", "timestamp": "1", "proposer": strings.Repeat("A", 58)}) {
		t.Error("bad checksum")
	}
}

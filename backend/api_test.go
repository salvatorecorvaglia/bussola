package main

import (
	"bussola/internal/api"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func apiRequest(t *testing.T, h http.Handler, method, path, body string, want int) (ledger.Record, http.Header) {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != want || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%s %s: got %d %s, want %d", method, path, w.Code, w.Body.String(), want)
	}
	var d ledger.Record
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	message := http.StatusText(want)
	if want == 400 && strings.HasSuffix(path, "network=missing") {
		message = "Unknown network"
	}
	if want == 400 && path == "abi/decode" && body == "{}" {
		message = "Unsupported ARC-4 signature or argument mismatch"
	}
	if want >= 400 && (d["code"] != float64(want) || d["error"] != message) {
		t.Fatalf("bad error envelope %v", d)
	}
	return d, w.Header()
}

func TestAPIValidation(t *testing.T) {
	svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		t.Errorf("invalid request reached provider: %s", path)
		return nil, 500
	})
	h := api.New(map[string]explorer.Service{"mainnet": svc}, 100)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"accounts/bad", 400}, {"accounts/" + zeroAddress + "/transactions?type=invalid", 400},
		{"accounts/" + zeroAddress + "/unknown", 404}, {"accounts/" + zeroAddress + "/", 404},
		{"accounts/" + zeroAddress + "/assets/extra", 404}, {"groups/AA", 400}, {"groups/!!!", 400},
		{"transactions/ABC", 400}, {"blocks/-1", 400}, {"assets/18446744073709551616", 400},
		{"applications/1.5", 400}, {"nfd/sub..algo", 400}, {"blocks/7/extra", 404},
		{"dashboard?network=missing", 400}, {"dashboard/stream?network=missing", 400},
		{"unknown/1", 404}, {"abi/other", 404}, {"accounts", 404},
	} {
		apiRequest(t, h, "GET", tc.path, "", tc.want)
	}
	for _, tc := range []struct{ method, path, allow string }{{"POST", "health", "GET"}, {"GET", "abi/decode", "POST"}} {
		_, hdr := apiRequest(t, h, tc.method, tc.path, "", 405)
		if hdr.Get("Allow") != tc.allow {
			t.Errorf("wrong Allow header %v", hdr)
		}
	}
}

func TestAPIABIRequestLimit(t *testing.T) {
	h := api.New(nil, 30)
	const body = `{"signature":"flag(bool)void","args":["wa0Rlw==","gA=="]}`
	padded := body + strings.Repeat(" ", 16384-len(body))
	d, _ := apiRequest(t, h, "POST", "abi/decode", padded, 200)
	values := ledger.List(d["values"])
	if len(values) != 1 || values[0] != "true" {
		t.Errorf("wrong decoded value %v", d)
	}
	for _, invalid := range []string{padded + " ", "{", body + body, `{"args":1}`, "{}"} {
		apiRequest(t, h, "POST", "abi/decode", invalid, 400)
	}
}

func TestAPIMetadata(t *testing.T) {
	h := api.New(map[string]explorer.Service{"testnet": {}, "mainnet": {}}, 30)
	d, hdr := apiRequest(t, h, "GET", "health", "", 200)
	if d["ok"] != true || hdr.Get("Cache-Control") != "no-store" {
		t.Errorf("health %v %v", d, hdr)
	}
	d, _ = apiRequest(t, h, "GET", "networks", "", 200)
	networks := ledger.List(d["networks"])
	if len(networks) != 2 || networks[0] != "mainnet" || networks[1] != "testnet" {
		t.Errorf("networks %v", d)
	}
	d, _ = apiRequest(t, h, "GET", "openapi.json", "", 200)
	if d["openapi"] == nil || len(ledger.Object(d["paths"])) == 0 {
		t.Error("empty API contract")
	}
}

func TestAPIRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := api.New(nil, 1)
		check := func(peer, path string, want int) {
			t.Helper()
			req := httptest.NewRequest("GET", "/api/v1/"+path, nil)
			req.RemoteAddr = peer
			req.Header.Set("X-Forwarded-For", "198.51.100."+peer[len(peer)-1:])
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != want || (want == 429 && w.Header().Get("Retry-After") != "1") {
				t.Fatalf("%s %s: got %d %v want %d", peer, path, w.Code, w.Header(), want)
			}
		}
		check("192.0.2.1:1000", "networks", 200)
		check("192.0.2.1:1001", "networks", 429)
		check("192.0.2.1:1001", "health", 200)
		check("192.0.2.2:1000", "networks", 200)
		time.Sleep(time.Second - time.Nanosecond)
		check("192.0.2.1:1002", "networks", 429)
		time.Sleep(time.Nanosecond)
		check("192.0.2.1:1002", "networks", 200)
		time.Sleep(2 * time.Minute)
		check("192.0.2.1:1002", "networks", 200)
	})
}

func TestAPIDashboardFallback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeed(3, 4)
		svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
		h := api.New(map[string]explorer.Service{"mainnet": svc}, 30)
		_, hdr := apiRequest(t, h, "GET", "dashboard", "", 200)
		if hdr.Get("X-Bussola-Stale") != "" {
			t.Error("fresh data marked stale")
		}
		f.fail, f.code = "/v2/status", 503
		d, hdr := apiRequest(t, h, "GET", "dashboard", "", 200)
		if hdr.Get("X-Bussola-Stale") != "true" || d["stale"] != true || d["round"] != "3" {
			t.Errorf("bad fallback %v %v", d, hdr)
		}
		apiRequest(t, h, "GET", "ready", "", 503)
		time.Sleep(31 * time.Second)
		apiRequest(t, h, "GET", "dashboard", "", 503)
	})
}

// Exercise the external JSON field names after conversion to owned response types.
func wireResult(value any, err error) (ledger.Record, int) {
	if err != nil {
		return nil, api.Status(err)
	}
	data, e := json.Marshal(value)
	if e != nil {
		panic(e)
	}
	var record ledger.Record
	if e = json.Unmarshal(data, &record); e != nil {
		panic(e)
	}
	return record, api.Status(err)
}
func lookupStatus(value ledger.Record, err error) (ledger.Record, int) { return value, api.Status(err) }

func TestCanonicalBlockCache(t *testing.T) {
	calls := 0
	svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		calls++
		return ledger.Record{"round": "7"}, 200
	})
	h := api.New(map[string]explorer.Service{"mainnet": svc}, 100)
	for _, id := range []string{"007", "7"} {
		apiRequest(t, h, "GET", "blocks/"+id, "", 200)
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestOverloadRecovery(t *testing.T) {
	entered := make(chan struct{}, 4)
	unblock := make(chan struct{})
	svc := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
		entered <- struct{}{}
		<-unblock
		return ledger.Record{"round": "7"}, 200
	})
	h := api.New(map[string]explorer.Service{"mainnet": svc}, 100)
	done := make(chan int, 4)
	for _, id := range []string{"1", "2", "3", "4"} {
		go func() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/blocks/"+id, nil))
			done <- w.Code
		}()
	}
	for range 4 {
		<-entered
	}
	_, hdr := apiRequest(t, h, "GET", "dashboard", "", 503)
	apiRequest(t, h, "GET", "blocks/7", "", 503)
	apiRequest(t, h, "GET", "health", "", 200)
	close(unblock)
	for range 4 {
		if <-done != 200 {
			t.Error("failed admitted request")
		}
	}
	if hdr.Get("Retry-After") == "" {
		t.Error("missing retry hint")
	}
	apiRequest(t, h, "GET", "blocks/7", "", 200)
}

func TestDashboardLeaderCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeed(3, 4)
		calls := 0
		svc := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				calls++
				if calls == 1 {
					<-ctx.Done()
					return nil, 504
				}
			}
			return f.read(path)
		})
		h := api.New(map[string]explorer.Service{"mainnet": svc}, 100)
		get := func(ctx context.Context) chan int {
			result := make(chan int, 1)
			go func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/dashboard", nil))
				result <- w.Code
			}()
			synctest.Wait()
			return result
		}
		leader, cancel := context.WithCancel(t.Context())
		first := get(leader)
		next := get(t.Context())
		waiting, stop := context.WithCancel(t.Context())
		last := get(waiting)
		stop()
		if <-last != 504 {
			t.Fatal("canceled waiter")
		}
		cancel()
		if <-first != 504 || <-next != 200 || calls != 2 {
			t.Fatal("canceled refresh was shared")
		}
	})
}

func TestContainerHealthProbe(t *testing.T) {
	srv := httptest.NewServer(api.New(nil, 30))
	defer srv.Close()
	if err := checkHealth(srv.URL + "/api/v1/health"); err != nil {
		t.Fatal(err)
	}
	if checkHealth(srv.URL+"/api/v1/unknown") == nil || checkHealth("invalid") == nil {
		t.Fatal("failed probe reported healthy")
	}
}

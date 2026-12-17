package main

import (
	"bussola/internal/cache"
	"bussola/internal/config"
	"bussola/internal/explorer"
	"bussola/internal/gateway"
	"bussola/internal/ledger"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixtureGateway() *gateway.Gateway {
	return gateway.New(config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": {URL: "https://fixture.invalid"}}}}, providerFunc(func(r *http.Request) (*http.Response, error) {
		round := strings.TrimPrefix(r.URL.Path, "/v2/blocks/")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"round":` + round + `,"timestamp":123,"transactions":[]}`))}, nil
	}))
}
func BenchmarkGatewayHit(b *testing.B) {
	g := fixtureGateway()
	for b.Loop() {
		g.Get(b.Context(), "mainnet", "INDEXER", "/v2/blocks/5", 3600)
	}
}
func BenchmarkAssetPage(b *testing.B) {
	s := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
		if strings.HasPrefix(path, "/v2/assets/") {
			return ledger.Record{"asset": ledger.Record{"params": ledger.Record{"name": "Sample"}}}, 200
		}
		var items []any
		for i := range 25 {
			items = append(items, ledger.Record{"amount": "100", "asset-id": ledger.Text(i)})
		}
		return ledger.Record{"assets": items}, 200
	})
	for b.Loop() {
		s.Lookup(b.Context(), explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets"})
	}
}
func BenchmarkLargeBlock(b *testing.B) {
	tx := `{"sender":"` + zeroAddress + `","id":"` + strings.Repeat("A", 52) + `","tx-type":"pay"}`
	payload := `{"round":5,"timestamp":1,"transactions":[` + strings.Repeat(tx+",", 999) + tx + "]}"
	h := handler(config.Config{RequestsPerSecond: 100000, Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": {URL: "https://fixture.invalid"}}}}, providerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	}))
	for b.Loop() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1/blocks/5", nil))
	}
}
func TestSustainedLoad(t *testing.T) {
	if os.Getenv("BUSSOLA_LOAD") != "1" && os.Getenv("BUSSOLA_LOAD") != "long" {
		t.Skip("opt-in heap and concurrency test")
	}
	g := fixtureGateway()
	cycles := 24
	if os.Getenv("BUSSOLA_LOAD") == "long" {
		cycles = 60
	}
	for cycle := range cycles {
		var samples [8][]time.Duration
		var wg sync.WaitGroup
		started := time.Now()
		for worker := range 8 {
			wg.Go(func() {
				for i := 0; time.Since(started) < 5*time.Second; i++ {
					before := time.Now()
					_, code := g.Get(t.Context(), "mainnet", "INDEXER", "/v2/blocks/"+ledger.Text((i+worker*257)%4096), 3600)
					samples[worker] = append(samples[worker], time.Since(before))
					if code != 200 {
						t.Errorf("status %d", code)
						return
					}
					time.Sleep(time.Millisecond)
				}
			})
		}
		wg.Wait()
		latencies := slices.Concat(samples[:]...)
		slices.Sort(latencies)
		t.Logf("requests=%d p50=%v p95=%v p99=%v", len(latencies), latencies[len(latencies)/2], latencies[len(latencies)*95/100], latencies[len(latencies)*99/100])
		runtime.GC()
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		t.Logf("cycle %d heap=%d goroutines=%d", cycle, memory.HeapAlloc, runtime.NumGoroutine())
	}
	runtime.KeepAlive(g)
}

// Short-lived cold entries should release their backing arrays under continuing traffic.
func TestColdRetention(t *testing.T) {
	if os.Getenv("BUSSOLA_LOAD") != "1" {
		t.Skip("opt-in heap test")
	}
	store := cache.New()
	heap := func() uint64 { runtime.GC(); var m runtime.MemStats; runtime.ReadMemStats(&m); return m.HeapAlloc }
	baseline := heap()
	for i := range 256 {
		store.Get(t.Context(), ledger.Text(i), time.Second, func() ([]byte, int) { return make([]byte, 128<<10), 200 })
	}
	full := heap()
	time.Sleep(1100 * time.Millisecond)
	for range 300 {
		store.Get(t.Context(), "hot", time.Hour, func() ([]byte, int) { return []byte("ok"), 200 })
	}
	after := heap()
	runtime.KeepAlive(store)
	t.Logf("baseline=%d full=%d after=%d", baseline, full, after)
	if after > baseline+4<<20 {
		t.Error("expired entries still resident")
	}
}

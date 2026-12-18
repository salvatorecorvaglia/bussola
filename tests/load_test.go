package main

import (
	"bussola/internal/cache"
	"bussola/internal/config"
	"bussola/internal/explorer"
	"bussola/internal/gateway"
	"bussola/internal/ledger"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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
		g.Get(b.Context(), "mainnet", "INDEXER", "/v2/blocks/5", time.Hour)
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
	var warm uint64
	for cycle := range cycles {
		var samples [8][]time.Duration
		var wg sync.WaitGroup
		started := time.Now()
		for worker := range 8 {
			wg.Go(func() {
				for i := 0; time.Since(started) < 5*time.Second; i++ {
					before := time.Now()
					_, code := g.Get(t.Context(), "mainnet", "INDEXER", "/v2/blocks/"+ledger.Text((i+worker*257)%4096), time.Hour)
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
		if cycle == 3 {
			warm = memory.HeapAlloc
		}
		if cycle > 3 && memory.HeapAlloc > warm+8<<20 {
			t.Fatalf("heap grew from %d to %d", warm, memory.HeapAlloc)
		}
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

func TestMixedActivity(t *testing.T) {
	tx := `{"sender":"` + zeroAddress + `","id":"` + strings.Repeat("A", 52) + `","tx-type":"pay","extension":"9007199254740993"}`
	block := `{"round":5,"timestamp":60,"transactions":[` + strings.Repeat(tx+",", 999) + tx + "]}"
	ep := config.Endpoint{URL: "https://fixture.invalid"}
	responses := map[string]string{"/v2/status": `{"last-round":5}`, "/v2/ledger/supply": `{"online-money":1}`, "/v2/block-headers": `{"blocks":[{"round":5,"timestamp":60}]}`, "/v2/blocks/5": block, "/v2/accounts/" + zeroAddress + "/assets": `{"assets":[]}`}
	h := handler(config.Config{RequestsPerSecond: 1000, Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": ep, "ALGOD": ep}}}, providerFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(responses[r.URL.Path]))}, nil
	}))
	var workers sync.WaitGroup
	for _, path := range []string{"dashboard", "blocks/5", "accounts/" + zeroAddress + "/assets"} {
		for range 3 {
			workers.Go(func() {
				for range 8 {
					w := httptest.NewRecorder()
					h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/"+path, nil))
					if w.Code != 200 || path != "accounts/"+zeroAddress+"/assets" && !strings.Contains(w.Body.String(), "9007199254740993") {
						t.Errorf("%s status %d", path, w.Code)
						return
					}
				}
			})
		}
	}
	workers.Wait()
}

// Exercise cache misses on unique rounds, including validation and encoding.
// Distinct IDs and repeated participants approximate a batch of payments.
func BenchmarkColdBlock(b *testing.B) {
	var tx strings.Builder
	for i := range 1000 {
		if i > 0 {
			tx.WriteByte(',')
		}
		id := sha256.Sum256([]byte(strconv.Itoa(i)))
		fmt.Fprintf(&tx, `{"sender":%q,"id":%q,"tx-type":"pay","fee":1000,"payment-transaction":{"receiver":%q,"amount":9007199254740993},"extension":{"seq":%d}}`, zeroAddress, base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(id[:]), zeroAddress, i)
	}
	suffix := `,"timestamp":123,"transactions":[` + tx.String() + "]}"
	h := handler(config.Config{RequestsPerSecond: 100000, Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": {URL: "https://fixture.invalid"}}}}, providerFunc(func(r *http.Request) (*http.Response, error) {
		prefix := `{"round":` + strings.TrimPrefix(r.URL.Path, "/v2/blocks/")
		return &http.Response{StatusCode: 200, ContentLength: int64(len(prefix) + len(suffix)), Body: io.NopCloser(io.MultiReader(strings.NewReader(prefix), strings.NewReader(suffix)))}, nil
	}))
	round := 0
	for b.Loop() {
		round++
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/blocks/"+strconv.Itoa(round), nil))
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte(`"amount":"9007199254740993"`)) || !bytes.Contains(w.Body.Bytes(), []byte(`"seq":"999"`)) {
			b.Fatal(w.Code)
		}
	}
}

func BenchmarkConcurrentBlocks(b *testing.B) {
	benchmarkConcurrentBlocks(b, false)
}

// Compare against a page where adjacent addresses never repeat. This
// isolates JSON and ledger work from the self-transfer checksum fast path.
func BenchmarkConcurrentBlocksDistinct(b *testing.B) {
	benchmarkConcurrentBlocks(b, true)
}

func benchmarkConcurrentBlocks(b *testing.B, distinct bool) {
	var rows strings.Builder
	for i := range 1500 {
		sum := sha256.Sum256([]byte(strconv.Itoa(i)))
		if i > 0 {
			rows.WriteByte(',')
		}
		sender, receiver := zeroAddress, zeroAddress
		if distinct {
			other := sha256.Sum256(sum[:])
			sender, receiver = ledger.Address(sum[:]), ledger.Address(other[:])
		}
		fmt.Fprintf(&rows, `{"id":"%s","sender":"%s","tx-type":"pay","fee":1000,"payment-transaction":{"amount":18446744073709551615,"receiver":"%s"},"note":"%s"}`, base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(sum[:]), sender, receiver, strings.Repeat("x", 512))
	}
	suffix := `,"timestamp":123,"transactions":[` + rows.String() + "]}"
	h := handler(config.Config{RequestsPerSecond: 100000, Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": {URL: "https://fixture.invalid"}}}}, providerFunc(func(r *http.Request) (*http.Response, error) {
		prefix := `{"round":` + strings.TrimPrefix(r.URL.Path, "/v2/blocks/")
		return &http.Response{StatusCode: 200, ContentLength: int64(len(prefix) + len(suffix)), Body: io.NopCloser(io.MultiReader(strings.NewReader(prefix), strings.NewReader(suffix)))}, nil
	}))
	var seq, ok atomic.Int64
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/blocks/"+strconv.FormatInt(seq.Add(1), 10), nil))
			switch w.Code {
			case 200:
				ok.Add(1)
			case 503:
				if w.Header().Get("Retry-After") == "" {
					b.Error("overload without retry delay")
				}
			default:
				b.Errorf("status %d", w.Code)
			}
		}
	})
	if ok.Load() == 0 {
		b.Fatal("no successful requests")
	}
	b.ReportMetric(float64(ok.Load())/b.Elapsed().Seconds(), "blocks/s")
}

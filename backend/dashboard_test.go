package main

import (
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type explorerSource func(context.Context, string, string, string, time.Duration) (ledger.Record, int)

func (f explorerSource) Get(ctx context.Context, network, kind, path string, ttl time.Duration) (ledger.Record, int) {
	return f(ctx, network, kind, path, ttl)
}

type feed struct {
	round   int
	headers []any
	fail    string
	code    int
}

func newFeed(round, n int) *feed {
	f := &feed{round: round}
	for i := round - n + 1; i <= round; i++ {
		f.headers = append(f.headers, ledger.Record{"round": strconv.Itoa(i), "timestamp": strconv.Itoa(100 + 2*i), "txn-counter": strconv.Itoa(3 * i)})
	}
	return f
}

func (f *feed) read(path string) (ledger.Record, int) {
	if path == f.fail {
		return nil, f.code
	}
	switch path {
	case "/v2/status":
		return ledger.Record{"last-round": strconv.Itoa(f.round)}, 200
	case "/v2/ledger/supply":
		return ledger.Record{"online-money": strconv.Itoa(f.round * 100)}, 200
	case fmt.Sprintf("/v2/block-headers?min-round=%d&max-round=%d&limit=41", max(0, f.round-40), f.round):
		return ledger.Record{"block-headers": f.headers}, 200
	}
	if round, ok := strings.CutPrefix(path, "/v2/blocks/"); ok {
		var tx []any
		for i := range 3 {
			tx = append(tx, ledger.Record{"tx-type": "pay", "id": fmt.Sprintf("%s-%d", round, i)})
		}
		return ledger.Record{"transactions": tx}, 200
	}
	return nil, 404
}

func dashboardService(read func(context.Context, string) (ledger.Record, int)) explorer.Service {
	return explorer.New(explorerSource(func(ctx context.Context, _, _, path string, _ time.Duration) (ledger.Record, int) {
		return read(ctx, path)
	}), "testnet", nil)
}

func TestDashboardFeed(t *testing.T) {
	f := newFeed(60, 41)
	var mu sync.Mutex
	var requests []string
	service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		if strings.HasPrefix(path, "/v2/blocks/") {
			mu.Lock()
			requests = append(requests, path)
			mu.Unlock()
		}
		return f.read(path)
	})
	data, status := wireResult(service.Dashboard(t.Context()))
	if status != 200 || data["indexed"] != "60" || data["stake"] != "6000" || data["warning"] != nil {
		t.Fatalf("dashboard: %d %v", status, data)
	}
	blocks, tx := ledger.List(data["blocks"]), ledger.List(data["transactions"])
	if len(blocks) != 10 || len(tx) != 15 || len(requests) < 5 || len(requests) > 6 {
		t.Fatalf("blocks=%d tx=%d requests=%v", len(blocks), len(tx), requests)
	}
	for i, b := range blocks {
		h := ledger.Object(b)
		if h["round"] != strconv.Itoa(60-i) || h["count"] != "3" {
			t.Errorf("block %d: %v", i, h)
		}
	}
	for i, raw := range tx {
		item := ledger.Object(raw)
		if item["id"] != fmt.Sprintf("%d-%d", 60-i/3, 2-i%3) || item["operation"] != "ALGO payment" {
			t.Errorf("transaction %d: %v", i, item)
		}
	}
	if ledger.Object(f.headers[40])["count"] != nil {
		t.Error("modified original header")
	}
}

func TestDashboardMetrics(t *testing.T) {
	for _, tc := range []struct {
		name         string
		n            int
		field, value string
		seconds, tps any
	}{
		{"complete", 21, "", "", 2.0, 1.5},
		{"short", 20, "", "", nil, nil},
		{"zero elapsed", 21, "timestamp", "100", nil, nil},
		{"time reversed", 21, "timestamp", "99", nil, nil},
		{"missing counter", 21, "txn-counter", "", 2.0, nil},
		{"falling counter", 21, "txn-counter", "0", 2.0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFeed(21, tc.n)
			last := ledger.Object(f.headers[tc.n-1])
			if tc.field != "" {
				if tc.value == "" {
					delete(last, tc.field)
				} else {
					last[tc.field] = tc.value
				}
			}
			service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
			d, status := wireResult(service.Dashboard(t.Context()))
			if status != 200 || d["seconds"] != tc.seconds || d["tps"] != tc.tps {
				t.Fatalf("status %d seconds=%v tps=%v", status, d["seconds"], d["tps"])
			}
		})
	}
}

func TestDashboardDegradation(t *testing.T) {
	for _, tc := range []struct {
		name, path, warning string
		degraded            bool
	}{
		{"stake", "/v2/ledger/supply", "Online stake unavailable", true},
		{"headers", "/v2/block-headers?min-round=0&max-round=3&limit=41", "No indexed headers", true},
		{"block", "/v2/blocks/2", "Incomplete block feed", true},
		{"lag", "", "Indexer catching up", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFeed(3, 4)
			f.fail, f.code = tc.path, 503
			if tc.name == "lag" {
				f.headers = f.headers[:2]
			}
			service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
			d, status := wireResult(service.Dashboard(t.Context()))
			if status != 200 || d["warning"] != tc.warning || (d["degraded"] == true) != tc.degraded {
				t.Fatalf("unexpected degradation: %d %v", status, d)
			}
			if tc.name == "block" && len(ledger.List(d["transactions"])) != 3 {
				t.Error("lost partial feed")
			}
			f.fail = "/v2/status"
			if _, status = wireResult(service.Dashboard(t.Context())); status != 503 {
				t.Error("incomplete snapshot retained")
			}
		})
	}
}

func TestDashboardSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeed(7, 8)
		service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
		start := time.Now()
		fresh, code := wireResult(service.Dashboard(t.Context()))
		if code != 200 || fresh["stale"] != nil {
			t.Fatal("missing initial feed")
		}
		checkStale := func(ctx context.Context) {
			t.Helper()
			d, status := wireResult(service.Dashboard(ctx))
			if status != 200 || d["stale"] != true || d["round"] != "7" || d["stake"] != "700" || d["asOf"] != start.UTC().Format(time.RFC3339) || d["warning"] == nil {
				t.Fatalf("expected complete stale snapshot: %d %v", status, d)
			}
			tx := ledger.List(d["transactions"])
			if len(tx) != 15 || ledger.Object(tx[0])["id"] != "7-2" {
				t.Fatalf("mixed feed: %v", tx)
			}
		}
		time.Sleep(time.Second)
		f = newFeed(8, 1)
		f.fail, f.code = "/v2/ledger/supply", 503
		checkStale(t.Context())
		f.fail = "/v2/status"
		for _, code := range []int{429, 502, 504} {
			f.code = code
			checkStale(t.Context())
		}
		f.code = 400
		if _, status := wireResult(service.Dashboard(t.Context())); status != 400 {
			t.Error("masked client error")
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if d, status := wireResult(service.Dashboard(ctx)); status != 504 || d != nil {
			t.Error("served canceled request")
		}
		f.code = 503
		time.Sleep(29 * time.Second)
		checkStale(t.Context())
		time.Sleep(time.Nanosecond)
		if d, status := wireResult(service.Dashboard(t.Context())); status != 503 || d != nil {
			t.Error("served expired snapshot")
		}
		f.fail = ""
		if d, status := wireResult(service.Dashboard(t.Context())); status != 200 || d["stale"] != nil || d["round"] != "8" {
			t.Fatalf("failed recovery: %v", d)
		}
	})
}

func TestDashboardOverlappingRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		type feedKey struct{}
		release := make(chan struct{})
		service := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			f := ctx.Value(feedKey{}).(*feed)
			if f.round == 1 && path == "/v2/status" {
				<-release
			}
			return f.read(path)
		})
		get := func(f *feed) ledger.Record {
			d, status := wireResult(service.Dashboard(context.WithValue(t.Context(), feedKey{}, f)))
			if status != 200 {
				t.Errorf("status %d", status)
			}
			return d
		}
		done := make(chan ledger.Record, 1)
		go func() { done <- get(newFeed(1, 2)) }()
		synctest.Wait()
		time.Sleep(time.Second)
		get(newFeed(2, 3))
		close(release)
		if d := <-done; d["round"] != "2" || d["stale"] != true {
			t.Error("unexpected first response")
		}
		d := get(&feed{fail: "/v2/status", code: 503})
		if d["stale"] != true || d["round"] != "2" {
			t.Fatalf("older refresh overwrote newer snapshot: %v", d)
		}
	})
}

func TestDashboardInvalidInput(t *testing.T) {
	for _, badPath := range []string{"/v2/status", "/v2/block-headers?min-round=0&max-round=1&limit=41"} {
		f := newFeed(1, 2)
		service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if path == badPath {
				return ledger.Record{"last-round": "-1", "blocks": []any{ledger.Record{"round": "1"}}}, 200
			}
			return f.read(path)
		})
		if d, status := wireResult(service.Dashboard(t.Context())); status != 502 || d != nil {
			t.Errorf("%s: got %d %v", badPath, status, d)
		}
	}
}

func TestDashboardEmptyBlock(t *testing.T) {
	f := newFeed(1, 2)
	ledger.Object(f.headers[1])["txn-counter"] = "0"
	service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		if path == "/v2/blocks/1" {
			t.Error("fetched known empty block")
		}
		if strings.HasPrefix(path, "/v2/block-headers?") {
			return ledger.Record{"blocks": f.headers}, 200
		}
		return f.read(path)
	})
	d, status := wireResult(service.Dashboard(t.Context()))
	blocks := ledger.List(d["blocks"])
	if status != 200 || len(blocks) != 2 || ledger.Object(blocks[0])["count"] != "0" || ledger.Object(blocks[1])["count"] != nil {
		t.Fatalf("bad counts: %v", blocks)
	}
}

func TestDashboardDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeed(1, 2)
		service := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				if _, ok := ctx.Deadline(); ok {
					<-ctx.Done()
					return nil, 504
				}
			}
			return f.read(path)
		})
		service.Dashboard(t.Context())
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if d, status := wireResult(service.Dashboard(ctx)); status != 200 || d["stale"] != true {
			t.Errorf("expected deadline fallback: %d %v", status, d)
		}
	})
}

func BenchmarkDashboard(b *testing.B) {
	f := newFeed(60, 41)
	service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		if strings.HasPrefix(path, "/v2/blocks/") {
			time.Sleep(time.Millisecond)
		}
		return f.read(path)
	})
	for b.Loop() {
		service.Dashboard(b.Context())
	}
}

func TestFailoverAndHeaderGaps(t *testing.T) {
	f := newFeed(60, 22)
	f.headers = append(f.headers[:9], f.headers[10:]...)
	service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
	d, status := wireResult(service.Dashboard(t.Context()))
	if status != 200 || d["seconds"] != nil || d["tps"] != nil {
		t.Fatal("gap", d)
	}
	f = newFeed(58, 41)
	d, status = wireResult(service.Dashboard(t.Context()))
	if status != 502 {
		t.Fatal("regression", d)
	}
	f = newFeed(60, 41)
	d, status = wireResult(service.Dashboard(t.Context()))
	if status != 200 || d["seconds"] != 2.0 || d["stale"] != nil {
		t.Fatal("recovery", d)
	}
}

func TestActivityReuseAndCorrections(t *testing.T) {
	f := newFeed(60, 41)
	var requests atomic.Int32
	svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		if strings.HasPrefix(path, "/v2/blocks/") {
			requests.Add(1)
		}
		return f.read(path)
	})
	first, err := svc.Dashboard(t.Context())
	if err != nil || requests.Load() != 6 {
		t.Fatal(requests.Load(), err)
	}
	*first.Seconds = 9
	ledger.Object(first.Transactions[0])["id"] = "modified"
	f.fail, f.code = "/v2/status", 503
	stale, err := svc.Dashboard(t.Context())
	if err != nil || !stale.Stale || *stale.Seconds != 2 || ledger.Object(stale.Transactions[0])["id"] != "60-2" {
		t.Fatal(stale, err)
	}
	f.fail = ""
	current, err := svc.Dashboard(t.Context())
	if err != nil || requests.Load() != 6 || *current.Seconds != 2 {
		t.Fatal(current, err)
	}
	ledger.Object(f.headers[40])["timestamp"] = "260"
	corrected, err := svc.Dashboard(t.Context())
	if err != nil || *corrected.Seconds != 4 || *corrected.TPS != 0.75 {
		t.Fatal(corrected, err)
	}
	f = newFeed(61, 41)
	advanced, err := svc.Dashboard(t.Context())
	if err != nil || advanced.Round != "61" || requests.Load() != 7 || *advanced.Seconds != 2 {
		t.Fatal(advanced, err, requests.Load())
	}
}

func BenchmarkDashboardRounds(b *testing.B) {
	for _, mode := range []string{"cold", "warm", "advancing"} {
		b.Run(mode, func(b *testing.B) {
			f := newFeed(60, 41)
			read := func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) }
			svc := dashboardService(read)
			for b.Loop() {
				switch mode {
				case "cold":
					svc = dashboardService(read)
				case "advancing":
					f = newFeed(f.round+1, 41)
				}
				if _, err := svc.Dashboard(b.Context()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestIncompleteWindowsNeverReplaceSnapshot(t *testing.T) {
	for _, n := range []int{0, 1, 40} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			f := newFeed(60, n)
			service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) })
			partial, err := service.Dashboard(t.Context())
			if err != nil || partial.Warning == "" {
				t.Fatal("unmarked partial dashboard", partial, err)
			}
			f.fail, f.code = "/v2/status", 503
			if _, err = service.Dashboard(t.Context()); err != explorer.Unavailable {
				t.Fatal("partial dashboard became a snapshot", err)
			}
		})
	}
}

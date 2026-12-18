package main

import (
	"bussola/internal/api"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestAccountPagination(t *testing.T) {
	const cursor = "next+/=&?% space"
	for _, collection := range []string{"transactions", "created-assets", "created-apps", "created-applications"} {
		t.Run(collection, func(t *testing.T) {
			want := collection
			if want == "created-apps" {
				want = "created-applications"
			}
			source := explorerSource(func(_ context.Context, network, kind, path string, ttl time.Duration) (ledger.Record, int) {
				u, err := url.Parse(path)
				if err != nil {
					t.Fatal(err)
				}
				q := u.Query()
				if network != "testnet" || kind != "INDEXER" || ttl != 15*time.Second || u.Path != "/v2/accounts/"+zeroAddress+"/"+want || q.Get("limit") != "25" || q.Get("next") != cursor {
					t.Fatalf("unexpected lookup %s %s %s ttl=%d", network, kind, path, ttl)
				}
				result := ledger.Record{"next-token": "second+page="}
				if collection == "transactions" {
					if q.Get("tx-type") != "pay" || len(q) != 3 {
						t.Fatalf("bad filter %v", q)
					}
					result["transactions"] = []any{ledger.Record{"tx-type": "pay"}}
				} else if len(q) != 2 {
					t.Fatalf("extra params %v", q)
				}
				return result, 200
			})
			h := api.New(map[string]explorer.Service{"testnet": explorer.New(source, "testnet", nil)}, 30)
			path := "accounts/" + zeroAddress + "/" + collection + "?network=testnet&next=" + url.QueryEscape(cursor)
			if collection == "transactions" {
				path += "&type=pay"
			}
			d, _ := apiRequest(t, h, "GET", path, "", 200)
			if d["next-token"] != "second+page=" {
				t.Fatalf("lost next token: %v", d)
			}
			if collection == "transactions" {
				rows := ledger.List(d["transactions"])
				if len(rows) != 1 || ledger.Object(rows[0])["operation"] != "ALGO payment" {
					t.Errorf("missing explanation %v", rows)
				}
			}
		})
	}
}

func TestAssetEnrichment(t *testing.T) {
	var first, second atomic.Int32
	source := explorerSource(func(_ context.Context, _, kind, path string, ttl time.Duration) (ledger.Record, int) {
		if path == "/v2/accounts/"+zeroAddress+"/assets?limit=25" {
			return ledger.Record{"assets": []any{
				ledger.Record{"asset-id": "1", "amount": "50"}, ledger.Record{"asset-id": "2", "amount": "7"}, ledger.Record{"asset-id": "1", "amount": "9"},
			}}, 200
		}
		if kind != "INDEXER" || ttl != time.Minute {
			t.Errorf("unexpected metadata request %s ttl=%d", kind, ttl)
		}
		switch path {
		case "/v2/assets/1":
			first.Add(1)
			return ledger.Record{"asset": ledger.Record{"params": ledger.Record{"name": "Coin"}}}, 200
		case "/v2/assets/2":
			second.Add(1)
			return nil, 503
		default:
			t.Errorf("unexpected path %s", path)
			return nil, 404
		}
	})
	d, c := lookupStatus(explorer.New(source, "mainnet", nil).Lookup(t.Context(), explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets"}))
	rows := ledger.List(d["assets"])
	if c != 200 || len(rows) != 3 || first.Load() != 1 || second.Load() != 1 {
		t.Fatalf("status %d rows=%v requests=%d/%d", c, rows, first.Load(), second.Load())
	}
	for i, amount := range []string{"50", "7", "9"} {
		row := ledger.Object(rows[i])
		if row["amount"] != amount {
			t.Errorf("wrong balance %v", row)
		}
		if i == 1 {
			if row["params"] != nil {
				t.Error("unexpected metadata")
			}
		} else if ledger.Object(row["params"])["name"] != "Coin" {
			t.Errorf("missing metadata %v", row)
		}
	}
}

func TestAssetEnrichmentCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var active atomic.Int32
		svc := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if strings.HasPrefix(path, "/v2/accounts/") {
				var rows []any
				for i := range 8 {
					rows = append(rows, ledger.Record{"asset-id": strconv.Itoa(i)})
				}
				return ledger.Record{"assets": rows}, 200
			}
			active.Add(1)
			defer active.Add(-1)
			<-ctx.Done()
			return nil, 504
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan int, 1)
		go func() {
			_, c := lookupStatus(svc.Lookup(ctx, explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets"}))
			done <- c
		}()
		synctest.Wait()
		if active.Load() != 3 {
			t.Errorf("expected 3 concurrent lookups, got %d", active.Load())
		}
		cancel()
		if c := <-done; c != 504 || active.Load() != 0 {
			t.Errorf("status %d, active %d", c, active.Load())
		}
	})
}

func TestTransactionGroups(t *testing.T) {
	raw := []byte(strings.Repeat("\xfb\xff", 16))
	id := base64.RawURLEncoding.EncodeToString(raw)
	group := base64.StdEncoding.EncodeToString(raw)
	for name, want := range map[string]int{"missing": 200, "sorted": 200, "empty": 404, "mixed": 502, "unavailable": 503} {
		t.Run(name, func(t *testing.T) {
			svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
				if path != "/v2/transactions?group-id="+url.QueryEscape(group) {
					t.Fatalf("bad group query %s", path)
				}
				if name == "unavailable" {
					return nil, 503
				}
				if name == "empty" {
					return ledger.Record{"transactions": []any{}}, 200
				}
				var rows []any
				for i, offset := range []string{"10", "2", "2"} {
					rows = append(rows, ledger.Record{"id": strconv.Itoa(i), "group": group, "intra-round-offset": offset, "tx-type": "pay"})
				}
				if name == "missing" {
					delete(ledger.Object(rows[1]), "intra-round-offset")
				}
				if name == "mixed" {
					ledger.Object(rows[1])["group"] = "other"
				}
				return ledger.Record{"transactions": rows}, 200
			})
			d, c := lookupStatus(svc.Lookup(t.Context(), explorer.Lookup{Resource: "groups", ID: id}))
			if c != want {
				t.Fatalf("got %d want %d", c, want)
			}
			if c != 200 {
				if d != nil {
					t.Error("returned invalid group")
				}
				return
			}
			rows := ledger.List(d["transactions"])
			if len(rows) != 3 {
				t.Fatalf("wrong group length %d", len(rows))
			}
			if name == "missing" {
				if d["orderUnknown"] != true || ledger.Object(rows[0])["id"] != "0" {
					t.Fatal(d)
				}
				return
			}
			for i, wantID := range []string{"1", "2", "0"} {
				row := ledger.Object(rows[i])
				if row["id"] != wantID || row["operation"] != "ALGO payment" {
					t.Errorf("wrong row %d: %v", i, row)
				}
			}
		})
	}
}

func TestNameResolution(t *testing.T) {
	for _, tc := range []struct {
		name, address string
		expired       bool
		status, want  int
	}{
		{"valid", zeroAddress, false, 200, 200}, {"expired", zeroAddress, true, 200, 404}, {"bad checksum", strings.Repeat("A", 58), false, 200, 404}, {"offline", "", false, 503, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := explorer.New(explorerSource(func(_ context.Context, _, kind, path string, ttl time.Duration) (ledger.Record, int) {
				if kind != "NFD" || path != "/nfd/sub.name.algo" || ttl != 5*time.Minute {
					t.Fatalf("unexpected lookup %s %s %d", kind, path, ttl)
				}
				return ledger.Record{"name": "sub.name.algo", "state": "owned", "depositAccount": tc.address, "expired": tc.expired}, tc.status
			}), "mainnet", nil)
			d, c := lookupStatus(svc.Lookup(t.Context(), explorer.Lookup{Resource: "nfd", ID: "sub.name.algo"}))
			if c != tc.want || (c == 200 && d["address"] != zeroAddress) || (c != 200 && d != nil) {
				t.Fatalf("got %d %v", c, d)
			}
		})
	}
}

func TestMetadataBudgetIsShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		release := make(chan struct{})
		service := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if strings.HasPrefix(path, "/v2/accounts/") {
				var rows []any
				for i := range 25 {
					rows = append(rows, ledger.Record{"amount": "42", "asset-id": strconv.Itoa(i)})
				}
				return ledger.Record{"assets": rows}, 200
			}
			calls.Add(1)
			<-release
			return nil, 503
		})
		page := func() {
			result, err := service.Lookup(t.Context(), explorer.Lookup{Resource: "accounts", ID: zeroAddress, Collection: "assets"})
			if err != nil || len(ledger.List(result["assets"])) != 25 {
				t.Error(result, err)
			}
		}
		done := make(chan struct{})
		go func() { defer close(done); page() }()
		synctest.Wait()
		page()
		if calls.Load() != 3 {
			t.Fatal(calls.Load())
		}
		close(release)
		<-done
		page()
		if calls.Load() != 3 {
			t.Fatal("outage retries", calls.Load())
		}
		time.Sleep(3 * time.Second)
		page()
		if calls.Load() != 6 {
			t.Fatal("recovery probes", calls.Load())
		}
	})
}

func TestGroupPages(t *testing.T) {
	raw := make([]byte, 32)
	group := base64.StdEncoding.EncodeToString(raw)
	q := explorer.Lookup{Resource: "groups", ID: base64.RawURLEncoding.EncodeToString(raw)}
	for _, mode := range []string{"complete", "repeat", "duplicate", "mixed", "empty"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
				calls++
				if calls > 2 {
					t.Fatal("extra page", path)
				}
				if calls == 2 && !strings.HasSuffix(path, "&next=a%2Bb%2F%3D") {
					t.Fatal(path)
				}
				row := ledger.Record{"group": group, "intra-round-offset": strconv.Itoa(3 - calls)}
				if mode == "duplicate" {
					row["id"] = "same"
				}
				v := ledger.Record{"transactions": []any{row}}
				if calls == 1 || mode == "repeat" {
					v["next-token"] = "a+b/="
				} else if mode == "mixed" {
					row["group"] = "other"
				} else if mode == "empty" {
					v["transactions"] = []any{}
				}
				return v, 200
			})
			v, err := svc.Lookup(t.Context(), q)
			if mode != "complete" {
				if err != explorer.InvalidData {
					t.Fatal(err)
				}
				return
			}
			rows := ledger.List(v["transactions"])
			if err != nil || len(rows) != 2 || ledger.Object(rows[0])["intra-round-offset"] != "1" || v["next-token"] != nil {
				t.Fatal(v, err)
			}
			if _, err = svc.Lookup(t.Context(), q); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGroupRetry(t *testing.T) {
	for _, mode := range []string{"missing", "invalid", "oversized", "cancel", "encoding"} {
		t.Run(mode, func(t *testing.T) {
			raw := make([]byte, 32)
			q := explorer.Lookup{Resource: "groups", ID: base64.RawURLEncoding.EncodeToString(raw)}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
				calls++
				row := ledger.Record{"group": base64.StdEncoding.EncodeToString(raw)}
				page := ledger.Record{"transactions": []any{row}}
				if calls == 1 {
					switch mode {
					case "missing":
						page["transactions"] = []any{}
					case "invalid":
						page["next-token"] = 42
					case "oversized":
						page["transactions"] = make([]any, 17)
					case "cancel":
						page["next-token"] = "a"
						cancel()
					case "encoding":
						page["extension"] = func() {}
					}
				}
				return page, 200
			})
			if _, err := svc.Lookup(ctx, q); err == nil {
				t.Fatal(mode)
			}
			if _, err := svc.Lookup(t.Context(), q); err != nil || calls != 2 {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestSharedGroupFixture(t *testing.T) {
	raw, err := os.ReadFile("../tests/frontend/group-pages.json")
	if err != nil {
		t.Fatal(err)
	}
	var pages []ledger.Record
	if err = json.Unmarshal(raw, &pages); err != nil {
		t.Fatal(err)
	}
	calls := 0
	svc := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
		page := pages[calls]
		calls++
		if !ledger.Valid(path, page) {
			t.Fatal("invalid group page", calls)
		}
		return page, 200
	})
	result, err := svc.Lookup(t.Context(), explorer.Lookup{Resource: "groups", ID: strings.Repeat("A", 43)})
	if err != nil || len(ledger.List(result["transactions"])) != 4 || result["orderUnknown"] != true {
		t.Fatal(result, err)
	}
}

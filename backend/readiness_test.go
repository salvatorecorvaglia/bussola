package main

import (
	"bussola/internal/ledger"
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestReadiness(t *testing.T) {
	for _, tc := range []struct {
		name        string
		node, index int
		field       string
		value       any
		ready       bool
	}{
		{"synced", 200, 200, "round", "100", true},
		{"ahead", 200, 200, "round", "101", true},
		{"lag 40", 200, 200, "round", "60", true},
		{"lag 41", 200, 200, "round", "59", false},
		{"node unavailable", 503, 200, "", nil, false},
		{"index unavailable", 200, 503, "", nil, false},
		{"node round overflow", 200, 200, "last-round", "18446744073709551616", false},
		{"catching up", 200, 200, "catchup-time", "1", false},
		{"unknown catchup", 200, 200, "catchup-time", nil, false},
		{"bad index round", 200, 200, "round", "-1", false},
		{"migration", 200, 200, "is-migrating", true, false},
		{"unknown migration", 200, 200, "is-migrating", nil, false},
		{"database unavailable", 200, 200, "db-available", false, false},
		{"unknown database", 200, 200, "db-available", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := ledger.Record{"last-round": "100", "catchup-time": "0"}
			index := ledger.Record{"round": "100", "is-migrating": false, "db-available": true}
			_, nodeField := node[tc.field]
			if nodeField {
				node[tc.field] = tc.value
			} else if tc.field != "" {
				index[tc.field] = tc.value
			}
			calls := 0
			service := dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
				calls++
				switch path {
				case "/v2/status":
					return node, tc.node
				case "/health":
					return index, tc.index
				default:
					t.Fatalf("unexpected path %s", path)
					return nil, 404
				}
			})
			d, status := wireResult(service.Ready(t.Context()))
			if tc.ready {
				if status != 200 || d["ready"] != true || d["network"] != "testnet" {
					t.Errorf("unexpected readiness: %d %v", status, d)
				}
			} else if status != 503 || d != nil {
				t.Errorf("expected 503, got %d %v", status, d)
			}
			wantCalls := 2
			if nodeField || tc.node != 200 {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Errorf("got %d calls want %d", calls, wantCalls)
			}
		})
	}
}

func TestReadinessSharedDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := dashboardService(func(ctx context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				time.Sleep(3 * time.Second)
				return ledger.Record{"last-round": "100", "catchup-time": "0"}, 200
			}
			<-ctx.Done()
			return nil, 504
		})
		start := time.Now()
		if _, status := wireResult(service.Ready(t.Context())); status != 503 || time.Since(start) != 4*time.Second {
			t.Errorf("status=%d elapsed=%v", status, time.Since(start))
		}
	})
}

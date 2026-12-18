package gateway_test

import (
	"bussola/internal/config"
	"bussola/internal/gateway"
	"bussola/internal/ledger"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type providerFunc func(*http.Request) (*http.Response, error)

func (f providerFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testGateway(fallback bool, transport providerFunc) *gateway.Gateway {
	ep := config.Endpoint{URL: "https://primary.invalid", Token: "first"}
	if fallback {
		ep.FallbackURL = "https://backup.invalid"
		ep.FallbackToken = "second"
	}
	endpoints := map[string]config.Endpoint{"INDEXER": ep, "ALGOD": ep}
	return gateway.New(config.Config{ProviderConcurrency: 1, Networks: map[string]map[string]config.Endpoint{"mainnet": endpoints, "testnet": endpoints}}, transport)
}
func providerResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const blockBody = `{"round":7,"timestamp":1,"extra":{"name":"original"}}`
const blockPath = "/v2/blocks/7"

func TestGatewayFailover(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   int
		retry  bool
	}{
		{"success", 200, blockBody, 200, false},
		{"invalid", 400, "", 400, false}, {"missing", 404, "", 404, false},
		{"unauthorized", 401, "", 502, false}, {"forbidden", 403, "", 502, false},
		{"server", 503, "", 200, true}, {"limited", 429, "", 200, true},
		{"redirect", 302, "", 200, true}, {"malformed", 200, "{", 200, true},
		{"array", 200, "[]", 200, true}, {"incomplete", 200, "{}", 200, true},
		{"offline", 0, "", 200, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hosts []string
			g := testGateway(true, func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				token := "first"
				if r.URL.Host == "backup.invalid" {
					token = "second"
				}
				if r.Header.Get("X-Indexer-API-Token") != token || r.Header.Get("X-Algo-API-Token") != "" {
					t.Error("wrong credential or header")
				}
				if token == "second" {
					return providerResponse(200, blockBody), nil
				}
				if tc.status == 0 {
					return nil, io.ErrUnexpectedEOF
				}
				res := providerResponse(tc.status, tc.body)
				if tc.status == 302 {
					res.Header.Set("Location", "https://redirect.invalid/")
				}
				return res, nil
			})
			data, status := g.Get(t.Context(), "mainnet", "INDEXER", blockPath, time.Minute)
			want := []string{"primary.invalid"}
			if tc.retry {
				want = append(want, "backup.invalid")
			}
			if status != tc.want || !slices.Equal(hosts, want) || (status == 200 && data["round"] != "7") || (status != 200 && data != nil) {
				t.Fatalf("status=%d hosts=%v body=%v", status, hosts, data)
			}
		})
	}
}

func TestGatewayCacheIsolation(t *testing.T) {
	calls := 0
	g := testGateway(false, func(r *http.Request) (*http.Response, error) {
		calls++
		return providerResponse(200, blockBody), nil
	})
	for i, network := range []string{"mainnet", "testnet", "mainnet", "testnet"} {
		data, status := g.Get(t.Context(), network, "INDEXER", blockPath, time.Minute)
		extra := ledger.Object(data["extra"])
		if status != 200 || extra["name"] != "original" || calls != min(i+1, 2) {
			t.Fatalf("%s status=%d calls=%d data=%v", network, status, calls, data)
		}
		extra["name"] = "changed"
	}
}

func TestGatewayBreaker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		g := testGateway(false, func(r *http.Request) (*http.Response, error) {
			calls++
			if calls <= 3 {
				return providerResponse(500, ""), nil
			}
			if calls == 4 {
				res := providerResponse(429, "")
				res.Header.Set("Retry-After", "36000")
				return res, nil
			}
			return providerResponse(200, blockBody), nil
		})
		check := func(code, count int) {
			t.Helper()
			_, status := g.Get(t.Context(), "mainnet", "INDEXER", blockPath, 0)
			if status != code || calls != count {
				t.Fatalf("got %d after %d calls, want %d after %d", status, calls, code, count)
			}
		}
		for i := 1; i <= 3; i++ {
			check(502, i)
		}
		time.Sleep(5*time.Second - time.Nanosecond)
		check(503, 3)
		time.Sleep(time.Nanosecond)
		check(429, 4)
		time.Sleep(time.Minute - time.Nanosecond)
		check(503, 4)
		time.Sleep(time.Nanosecond)
		check(200, 5)
		check(200, 6)
	})
}

func TestGatewayTimeoutReleasesSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var hosts []string
		g := testGateway(true, func(r *http.Request) (*http.Response, error) {
			hosts = append(hosts, r.URL.Host)
			if len(hosts) == 1 {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return providerResponse(200, blockBody), nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		defer cancel()
		start := time.Now()
		for range 2 {
			if _, status := g.Get(ctx, "mainnet", "INDEXER", blockPath, 0); status != 200 {
				t.Fatalf("status=%d", status)
			}
		}
		if time.Since(start) != 2*time.Second || !slices.Equal(hosts, []string{"primary.invalid", "backup.invalid", "primary.invalid"}) {
			t.Fatalf("elapsed=%s hosts=%v", time.Since(start), hosts)
		}
	})
}

func TestGatewayBodyLimit(t *testing.T) {
	const limit = 16 << 20
	for _, tc := range []struct {
		size   int
		length int64
		want   int
	}{
		{limit, -1, 200},
		{limit + 1, -1, 502},
		{4096, 4096, 200},
		{limit + 1, 4096, 502},
		{len(blockBody), limit + 1, 502},
	} {
		g := testGateway(false, func(r *http.Request) (*http.Response, error) {
			response := providerResponse(200, blockBody+strings.Repeat(" ", tc.size-len(blockBody)))
			response.ContentLength = tc.length
			return response, nil
		})
		_, status := g.Get(t.Context(), "mainnet", "INDEXER", blockPath, 0)
		if status != tc.want {
			t.Errorf("%d bytes, declared %d: got %d want %d", tc.size, tc.length, status, tc.want)
		}
	}
}

func TestGatewaySingleRecoveryProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		calls := 0
		g := testGateway(false, func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				res := providerResponse(429, "")
				res.Header.Set("Retry-After", time.Now().UTC().Add(12*time.Second).Format(http.TimeFormat))
				return res, nil
			}
			if calls == 2 {
				<-release
			}
			return providerResponse(200, blockBody), nil
		})
		get := func(path string) int {
			_, status := g.Get(t.Context(), "mainnet", "INDEXER", path, 0)
			return status
		}
		if get(blockPath) != 429 {
			t.Fatal("expected initial rate limit")
		}
		time.Sleep(11 * time.Second)
		if get(blockPath) != 503 {
			t.Fatal("ignored HTTP-date retry delay")
		}
		time.Sleep(time.Second)
		done := make(chan int, 1)
		go func() { done <- get(blockPath) }()
		synctest.Wait()
		// Different keys bypass cache coalescing while sharing the circuit.
		if status := get("/v2/blocks/8"); status != 503 || calls != 2 {
			t.Errorf("concurrent probe: status=%d calls=%d", status, calls)
		}
		close(release)
		if <-done != 200 || get(blockPath) != 200 || calls != 3 {
			t.Errorf("failed to resume traffic, calls=%d", calls)
		}
	})
}

func TestGatewayQueuedCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		calls := 0
		g := testGateway(false, func(r *http.Request) (*http.Response, error) {
			calls++
			<-release
			return providerResponse(200, blockBody), nil
		})
		done := make(chan int, 1)
		go func() {
			_, status := g.Get(t.Context(), "mainnet", "INDEXER", blockPath, 0)
			done <- status
		}()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, status := g.Get(ctx, "testnet", "INDEXER", blockPath, 0)
		if status != 504 || calls != 1 {
			t.Errorf("queued request got %d after %d calls", status, calls)
		}
		close(release)
		if <-done != 200 {
			t.Error("original request interrupted")
		}
		if _, status := g.Get(t.Context(), "testnet", "INDEXER", blockPath, 0); status != 200 || calls != 2 {
			t.Errorf("slot unavailable after cancellation: %d calls=%d", status, calls)
		}
	})
}

func TestCancelDuringFailover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		started := make(chan struct{})
		g := testGateway(true, func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "primary.invalid" {
				return providerResponse(503, ""), nil
			}
			close(started)
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		done := make(chan int, 1)
		go func() { _, status := g.Get(ctx, "mainnet", "INDEXER", blockPath, time.Minute); done <- status }()
		<-started
		cancel()
		if status := <-done; status != 504 {
			t.Fatal(status)
		}
	})
}

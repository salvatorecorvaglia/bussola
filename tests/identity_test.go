package main

import (
	"bussola/internal/config"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

type providerFunc func(*http.Request) (*http.Response, error)

func (f providerFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLookupIdentity(t *testing.T) {
	const address = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAY5HFKQ"
	tx := strings.Repeat("A", 52)
	for _, tc := range []struct {
		resource, requested, correct, wrong, format, wrapper, field string
	}{
		{"blocks", "007", "7", "8", `{"round":%s,"timestamp":1}`, "", "round"},
		{"assets", "18446744073709551615", "18446744073709551615", "18446744073709551614", `{"asset":{"index":%s,"params":{"creator":"` + address + `","total":1,"decimals":0}}}`, "asset", "index"},
		{"applications", "0", "0", "1", `{"application":{"id":%s,"params":{"creator":"` + address + `"}}}`, "application", "id"},
		{"transactions", tx, tx, "B" + tx[1:], `{"transaction":{"id":"%s","sender":"` + address + `","tx-type":"pay"}}`, "transaction", "id"},
		{"accounts", address, address, strings.Repeat("B", 58), `{"address":"%s","amount":0}`, "", "address"},
	} {
		for _, fallback := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/fallback=%t", tc.resource, fallback), func(t *testing.T) {
				ep := config.Endpoint{URL: "https://primary.invalid"}
				if fallback {
					ep.FallbackURL = "https://fallback.invalid"
				}
				kind := "INDEXER"
				if tc.resource == "accounts" {
					kind = "ALGOD"
				}
				cfg := config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {kind: ep}}}
				path := "/" + tc.resource + "/" + tc.requested
				calls := 0
				h := handler(cfg, providerFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					host := "primary.invalid"
					if fallback && calls == 2 {
						host = "fallback.invalid"
					}
					if r.URL.Host != host || r.URL.Path != "/v2"+strings.Replace(path, "/blocks/007", "/blocks/7", 1) {
						t.Fatalf("unexpected provider request %s", r.URL)
					}
					id := tc.correct
					if calls == 1 {
						id = tc.wrong
					}
					return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(tc.format, id)))}, nil
				}))
				request := func(status, wantCalls int) map[string]any {
					t.Helper()
					w := httptest.NewRecorder()
					h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1"+path, nil))
					if w.Code != status || calls != wantCalls {
						t.Fatalf("got HTTP %d after %d provider calls, want %d after %d: %s", w.Code, calls, status, wantCalls, w.Body.String())
					}
					var body map[string]any
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					return body
				}
				if !fallback {
					body := request(502, 1)
					if body["code"] != float64(502) || body["error"] != "Bad Gateway" {
						t.Fatalf("unexpected error: %v", body)
					}
				}
				// The second successful read must come from the cache.
				for range 2 {
					body := request(200, 2)
					if tc.wrapper != "" {
						body, _ = body[tc.wrapper].(map[string]any)
					}
					if body[tc.field] != tc.correct {
						t.Fatalf("got %v, want %s", body, tc.correct)
					}
				}
			})
		}
	}
}

func TestNestedPrecisionAcrossCache(t *testing.T) {
	cfg := config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {"INDEXER": {URL: "https://primary.invalid"}}}}
	calls := 0
	h := handler(cfg, providerFunc(func(*http.Request) (*http.Response, error) {
		calls++
		const payload = `{"round":7,"timestamp":1,"extra":[{"values":[9007199254740993,18446744073709551615]}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(payload))}, nil
	}))
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/blocks/7", nil))
		var body struct{ Extra []struct{ Values []string } }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != 200 || calls != 1 || len(body.Extra) != 1 || !slices.Equal(body.Extra[0].Values, []string{"9007199254740993", "18446744073709551615"}) {
			t.Fatalf("after %d provider calls: %s", calls, w.Body.String())
		}
	}
}

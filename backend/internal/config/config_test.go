package config_test

import (
	"bussola/internal/api"
	"bussola/internal/config"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cleanConfig(t *testing.T) {
	t.Helper()
	for _, k := range []string{"LISTEN", "TRUSTED_PROXIES", "SSE_PER_PEER", "API_RPS", "PROVIDER_CONCURRENCY", "ABI_FILE", "ENABLED_NETWORKS"} {
		t.Setenv(k, "")
	}
	if err := os.Unsetenv("ENABLED_NETWORKS"); err != nil {
		t.Fatal(err)
	}
	for _, network := range []string{"MAINNET", "TESTNET"} {
		for _, kind := range []string{"ALGOD", "INDEXER", "NFD"} {
			for _, suffix := range []string{"URL", "TOKEN", "FALLBACK_URL", "FALLBACK_TOKEN"} {
				t.Setenv(network+"_"+kind+"_"+suffix, "")
			}
		}
	}
}

func TestConfigDefaults(t *testing.T) {
	cleanConfig(t)
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":8080" || c.RequestsPerSecond != 30 || c.ProviderConcurrency != 8 || len(c.Networks) != 2 {
		t.Fatal("unexpected server defaults")
	}
	for _, tc := range []struct{ network, kind, url string }{
		{"mainnet", "ALGOD", "https://mainnet-api.4160.nodely.dev"},
		{"testnet", "INDEXER", "https://testnet-idx.4160.nodely.dev"},
		{"mainnet", "NFD", "https://api.nf.domains"},
		{"testnet", "NFD", "https://api.testnet.nf.domains"},
	} {
		if c.Networks[tc.network][tc.kind].URL != tc.url {
			t.Errorf("unexpected %s %s default", tc.network, tc.kind)
		}
	}
}

func TestConfigOverrides(t *testing.T) {
	cleanConfig(t)
	t.Setenv("ENABLED_NETWORKS", " testnet ")
	t.Setenv("LISTEN", "127.0.0.1:8081")
	t.Setenv("TESTNET_INDEXER_URL", "https://primary.invalid/path///")
	t.Setenv("TESTNET_INDEXER_TOKEN", "first")
	t.Setenv("TESTNET_INDEXER_FALLBACK_URL", "https://backup.invalid:8080/")
	t.Setenv("TESTNET_INDEXER_FALLBACK_TOKEN", "second")
	for _, tc := range []struct {
		rate, slots string
		r, s        int
	}{{"1", "1", 1, 1}, {"100000", "1024", 100000, 1024}} {
		t.Setenv("API_RPS", tc.rate)
		t.Setenv("PROVIDER_CONCURRENCY", tc.slots)
		c, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if c.Listen != "127.0.0.1:8081" || c.RequestsPerSecond != tc.r || c.ProviderConcurrency != tc.s || len(c.Networks) != 1 || c.Networks["mainnet"] != nil {
			t.Fatal("server overrides not applied")
		}
		if c.Networks["testnet"]["INDEXER"] != (config.Endpoint{URL: "https://primary.invalid/path", Token: "first", FallbackURL: "https://backup.invalid:8080", FallbackToken: "second"}) {
			t.Error("wrong indexer configuration")
		}
		if c.Networks["testnet"]["NFD"] != (config.Endpoint{URL: "https://api.testnet.nf.domains"}) {
			t.Error("unexpected NFD configuration")
		}
	}
}

func TestConfigInvalid(t *testing.T) {
	cleanConfig(t)
	urls := []string{"///", "relative", "ftp://host", "https://", "https://user:secret@host", "https://host?", "https://host?q=1", "https://host#fragment", "https://%zz"}
	for key, values := range map[string][]string{
		"API_RPS": {"0", "100001", "abc"}, "PROVIDER_CONCURRENCY": {"-1", "0", "1025", "1.5"},
		"ENABLED_NETWORKS":  {"", "mainnet, mainnet", "unknown", "testnet,"},
		"MAINNET_ALGOD_URL": urls, "MAINNET_INDEXER_FALLBACK_URL": urls,
	} {
		for _, value := range values {
			t.Run(key, func(t *testing.T) {
				t.Setenv(key, value)
				_, err := config.Load()
				if err == nil {
					t.Errorf("accepted invalid %s value %q", key, value)
				} else if strings.Contains(err.Error(), "secret") {
					t.Error("credentials leaked in error")
				}
			})
		}
	}
}

func TestConfigABIFile(t *testing.T) {
	cleanConfig(t)
	path := filepath.Join(t.TempDir(), "abi.json")
	t.Setenv("ABI_FILE", path)
	if _, err := config.Load(); err == nil {
		t.Fatal("accepted missing ABI file")
	}
	for _, bad := range []string{"{", `{"invalid":{}}`, `{"mainnet":{"01":["a()void"]}}`, `{"mainnet":{"1":["invalid"]}}`, `{"mainnet":{"1":["bad(void)void"]}}`, `{"testnet":{"42":true}}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Load(); err == nil {
			t.Error("accepted invalid ABI file")
		}
	}
	if err := os.WriteFile(path, []byte(`{"testnet":{"1":["a()void"],"42":["read(uint64)void"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	sigs := cfg.Signatures["testnet"]["42"]
	if len(sigs) != 1 || sigs[0] != "read(uint64)void" || cfg.Signatures["mainnet"] != nil {
		t.Fatal("wrong ABI mapping")
	}
}

func TestOrphanFallback(t *testing.T) {
	cleanConfig(t)
	t.Setenv("MAINNET_INDEXER_FALLBACK_TOKEN", "unused")
	if _, err := config.Load(); err == nil {
		t.Fatal("missing fallback URL")
	}
}

func TestExplicitCredentialTarget(t *testing.T) {
	cleanConfig(t)
	t.Setenv("MAINNET_INDEXER_TOKEN", "private")
	if _, err := config.Load(); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("missing or unsafe configuration error")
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
}

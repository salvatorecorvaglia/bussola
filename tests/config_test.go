package main

import (
	"bussola/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cleanConfig(t *testing.T) {
	t.Helper()
	for _, k := range []string{"LISTEN", "API_RPS", "PROVIDER_CONCURRENCY", "ABI_FILE", "ENABLED_NETWORKS"} {
		t.Setenv(k, "")
	}
	if err := os.Unsetenv("ENABLED_NETWORKS"); err != nil {
		t.Fatal(err)
	}
	for _, network := range []string{"MAINNET", "TESTNET", "LOCALNET"} {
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
	if c.Listen != ":8080" || c.RequestsPerSecond != 30 || c.ProviderConcurrency != 8 || len(c.Networks) != 3 {
		t.Fatal("unexpected server defaults")
	}
	for _, tc := range []struct{ network, kind, url string }{
		{"mainnet", "ALGOD", "https://mainnet-api.4160.nodely.dev"},
		{"testnet", "INDEXER", "https://testnet-idx.4160.nodely.dev"},
		{"mainnet", "NFD", "https://api.nf.domains"},
		{"testnet", "NFD", "https://api.testnet.nf.domains"},
		{"localnet", "NFD", ""}, {"localnet", "ALGOD", "http://localhost:4001"}, {"localnet", "INDEXER", "http://localhost:8980"},
	} {
		if c.Networks[tc.network][tc.kind].URL != tc.url {
			t.Errorf("unexpected %s %s default", tc.network, tc.kind)
		}
	}
}

func TestConfigOverrides(t *testing.T) {
	cleanConfig(t)
	t.Setenv("ENABLED_NETWORKS", " testnet , localnet ")
	t.Setenv("LISTEN", "127.0.0.1:8081")
	t.Setenv("TESTNET_INDEXER_URL", "https://primary.invalid/path///")
	t.Setenv("TESTNET_INDEXER_TOKEN", "first")
	t.Setenv("TESTNET_INDEXER_FALLBACK_URL", "http://backup.invalid:8080/")
	t.Setenv("TESTNET_INDEXER_FALLBACK_TOKEN", "second")
	t.Setenv("LOCALNET_NFD_URL", "http://localhost:9000/")
	t.Setenv("LOCALNET_NFD_FALLBACK_URL", "https://unused.invalid")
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
		if c.Listen != "127.0.0.1:8081" || c.RequestsPerSecond != tc.r || c.ProviderConcurrency != tc.s || len(c.Networks) != 2 || c.Networks["mainnet"] != nil {
			t.Fatal("server overrides not applied")
		}
		if c.Networks["testnet"]["INDEXER"] != (config.Endpoint{URL: "https://primary.invalid/path", Token: "first", FallbackURL: "http://backup.invalid:8080", FallbackToken: "second"}) {
			t.Error("wrong indexer configuration")
		}
		if c.Networks["localnet"]["NFD"] != (config.Endpoint{URL: "http://localhost:9000"}) {
			t.Error("unexpected NFD configuration")
		}
	}
}

func TestConfigInvalid(t *testing.T) {
	cleanConfig(t)
	urls := []string{"///", "relative", "ftp://host", "https://", "https://user:secret@host", "https://host?", "https://host?q=1", "https://host#fragment", "https://%zz"}
	for key, values := range map[string][]string{
		"API_RPS": {"0", "100001", "abc"}, "PROVIDER_CONCURRENCY": {"-1", "0", "1025", "1.5"},
		"ENABLED_NETWORKS":  {"", "mainnet, mainnet", "unknown", "localnet,"},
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
	for _, bad := range []string{"{", `{"testnet":{"42":true}}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.Load(); err == nil {
			t.Error("accepted invalid ABI file")
		}
	}
	if err := os.WriteFile(path, []byte(`{"testnet":{"42":["read(uint64)void"]}}`), 0600); err != nil {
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

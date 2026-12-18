package config

import (
	"bussola/internal/decoder"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

type Endpoint struct{ URL, Token, FallbackURL, FallbackToken string }
type Config struct {
	Listen              string
	StreamsPerPeer      int
	TrustedProxies      []netip.Prefix
	ProviderConcurrency int
	RequestsPerSecond   int
	Networks            map[string]map[string]Endpoint
	Signatures          map[string]decoder.Signatures
}

func Load() (Config, error) {
	cfg := Config{Listen: env("LISTEN", ":8080"), Networks: make(map[string]map[string]Endpoint)}
	rate, err := strconv.Atoi(env("API_RPS", "30"))
	if err != nil || rate < 1 || rate > 100000 {
		return Config{}, fmt.Errorf("API_RPS must be between 1 and 100000")
	}
	cfg.RequestsPerSecond = rate
	cfg.StreamsPerPeer, err = strconv.Atoi(env("SSE_PER_PEER", "16"))
	if err != nil || cfg.StreamsPerPeer < 1 || cfg.StreamsPerPeer > 512 {
		return Config{}, fmt.Errorf("SSE_PER_PEER must be between 1 and 512")
	}
	if raw := os.Getenv("TRUSTED_PROXIES"); raw != "" {
		for _, cidr := range strings.Split(raw, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
			if err != nil {
				return Config{}, fmt.Errorf("invalid TRUSTED_PROXIES entry")
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
		}
	}
	cfg.ProviderConcurrency, err = strconv.Atoi(env("PROVIDER_CONCURRENCY", "8"))
	if err != nil || cfg.ProviderConcurrency < 1 || cfg.ProviderConcurrency > 1024 {
		return Config{}, fmt.Errorf("PROVIDER_CONCURRENCY must be between 1 and 1024")
	}
	enabled, set := os.LookupEnv("ENABLED_NETWORKS")
	if !set {
		enabled = "mainnet,testnet"
	}
	for _, raw := range strings.Split(enabled, ",") {
		n := strings.TrimSpace(raw)
		if (n != "mainnet" && n != "testnet") || cfg.Networks[n] != nil {
			return Config{}, fmt.Errorf("invalid or duplicate ENABLED_NETWORKS entry %q", n)
		}
		cfg.Networks[n] = make(map[string]Endpoint)
		for _, kind := range []string{"ALGOD", "INDEXER", "NFD"} {
			host := map[string]string{"ALGOD": "https://" + n + "-api.4160.nodely.dev", "INDEXER": "https://" + n + "-idx.4160.nodely.dev", "NFD": "https://api.nf.domains"}[kind]
			if n == "testnet" && kind == "NFD" {
				host = "https://api.testnet.nf.domains"
			}
			key := strings.ToUpper(n) + "_" + kind
			if os.Getenv(key+"_TOKEN") != "" && os.Getenv(key+"_URL") == "" {
				return Config{}, fmt.Errorf("%s_TOKEN requires explicit %s_URL", key, key)
			}
			host = env(key+"_URL", host)

			if host != "" && strings.TrimRight(host, "/") == "" {
				return Config{}, fmt.Errorf("invalid %s endpoint", key)
			}
			ep := Endpoint{URL: strings.TrimRight(host, "/"), Token: os.Getenv(key + "_TOKEN")}
			if kind != "NFD" {
				fallback := os.Getenv(key + "_FALLBACK_URL")
				ep.FallbackURL = strings.TrimRight(fallback, "/")
				if fallback != "" && ep.FallbackURL == "" {
					return Config{}, fmt.Errorf("invalid %s fallback", key)
				}
				ep.FallbackToken = os.Getenv(key + "_FALLBACK_TOKEN")
				if ep.FallbackToken != "" && ep.FallbackURL == "" {
					return Config{}, fmt.Errorf("%s fallback token requires fallback URL", key)
				}
			}
			for index, raw := range []string{ep.URL, ep.FallbackURL} {
				if raw == "" {
					continue
				}
				u, err := url.Parse(raw)
				if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(raw, "#") {
					return Config{}, fmt.Errorf("invalid %s endpoint", key)
				}
				token := []string{ep.Token, ep.FallbackToken}[index]
				if token != "" && u.Scheme != "https" && u.Hostname() != "localhost" && !net.ParseIP(u.Hostname()).IsLoopback() {
					return Config{}, fmt.Errorf("%s requires HTTPS for remote credentials", key)
				}
			}
			cfg.Networks[n][kind] = ep
		}
	}
	if file := os.Getenv("ABI_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return Config{}, fmt.Errorf("cannot read ABI_FILE")
		}
		if err = json.Unmarshal(data, &cfg.Signatures); err != nil || cfg.Signatures == nil {
			return Config{}, fmt.Errorf("invalid ABI_FILE")
		}
		for network, apps := range cfg.Signatures {
			if network != "mainnet" && network != "testnet" || apps == nil {
				return Config{}, fmt.Errorf("invalid ABI_FILE network")
			}
			for id, methods := range apps {
				n, e := strconv.ParseUint(id, 10, 64)
				if e != nil || strconv.FormatUint(n, 10) != id || len(methods) == 0 {
					return Config{}, fmt.Errorf("invalid ABI_FILE application")
				}
				for _, sig := range methods {
					if !decoder.ValidSignature(sig) {
						return Config{}, fmt.Errorf("unsupported ABI_FILE method")
					}
				}
			}
		}
	}
	return cfg, nil
}

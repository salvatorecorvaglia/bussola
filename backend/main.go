package main

import (
	"bussola/internal/api"
	"bussola/internal/config"
	"bussola/internal/explorer"
	"bussola/internal/gateway"
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var web embed.FS

func checkHealth(url string) error {
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	return nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		if err := checkHealth("http://127.0.0.1:8080/api/v1/health"); err != nil {
			log.Fatal(err)
		}
		if peak, err := os.ReadFile("/sys/fs/cgroup/memory.peak"); err == nil {
			log.Printf("Peak container bytes %s", peak)
		}
		return
	}
	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		log.Fatal(err)
	}
	if err = serve(ctx, listener, handler(cfg, nil)); err != nil {
		log.Fatal(err)
	}
}
func serve(ctx context.Context, listener net.Listener, srvHandler http.Handler) error {
	ctx, cancelServer := context.WithCancel(ctx)
	defer cancelServer()
	srv := http.Server{BaseContext: func(net.Listener) context.Context { return ctx }, Handler: srvHandler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	drained := make(chan error, 1)
	go func() {

		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		drained <- srv.Shutdown(deadline)
	}()
	err := srv.Serve(listener)
	cancelServer()
	shutdownErr := <-drained
	if err != http.ErrServerClosed {
		return err
	}
	return shutdownErr
}

func handler(cfg config.Config, transport http.RoundTripper) http.Handler {
	source := gateway.New(cfg, transport)
	services := make(map[string]explorer.Service)
	for name := range cfg.Networks {
		services[name] = explorer.New(source, name, cfg.Signatures[name])
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api.WithPeers(services, cfg.RequestsPerSecond, cfg.StreamsPerPeer, cfg.TrustedProxies))
	sub, _ := fs.Sub(web, "web")
	files := http.FileServerFS(sub)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			r.URL.Path = "/"
		} else {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}

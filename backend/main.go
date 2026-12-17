package main

import (
	"bussola/internal/api"
	"bussola/internal/config"
	"bussola/internal/explorer"
	"bussola/internal/gateway"
	"context"
	"embed"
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

func main() {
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
	srvHandler := handler(cfg, nil)
	srv := http.Server{BaseContext: func(net.Listener) context.Context { return ctx }, Addr: cfg.Listen, Handler: srvHandler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(deadline); err != nil {
			log.Print(err)
		}
	}()
	if e := srv.ListenAndServe(); e != http.ErrServerClosed {
		log.Fatal(e)
	}
	<-drained
}

func handler(cfg config.Config, transport http.RoundTripper) http.Handler {
	source := gateway.New(cfg, transport)
	services := make(map[string]explorer.Service)
	for name := range cfg.Networks {
		services[name] = explorer.New(source, name, cfg.Signatures[name])
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(services, cfg.Networks["localnet"]["NFD"].URL != "", cfg.RequestsPerSecond))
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

package main

import (
	"bufio"
	"bussola/internal/config"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestServerShutdownWithStream(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cfg := config.Config{Networks: map[string]map[string]config.Endpoint{"mainnet": {}}}
	done := make(chan error, 1)
	go func() { done <- serve(ctx, listener, handler(cfg, nil)) }()
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + listener.Addr().String() + streamPath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, "retry:") {
		t.Fatalf("stream %q %v", line, err)
	}
	cancel()
	if _, err = io.Copy(io.Discard, reader); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timeout")
	}
}
func TestWebHeaders(t *testing.T) {
	h := handler(config.Config{}, nil)
	for _, path := range []string{"/", "/block/5", "/assets/missing.js"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal(w.Header())
		}
		if path == "/assets/missing.js" {
			if w.Code != 404 {
				t.Fatal(w.Code)
			}
		} else if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
	}
}

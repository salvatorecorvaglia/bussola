package main

import (
	"bufio"
	"bussola/internal/config"
	"bussola/internal/ledger"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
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

// Fill a real TCP send buffer and leave the client idle until the stream's
// production write deadline releases the subscriber.
func TestSlowStreamDeadline(t *testing.T) {
	if os.Getenv("BUSSOLA_SLOW_STREAM") != "1" {
		t.Skip("opt-in TCP deadline test")
	}
	f := newFeed(1, 1)
	ledger.Object(f.headers[0])["extension"] = strings.Repeat("x", 8<<20)
	h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) { return f.read(path) }))
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { defer close(done); h.ServeHTTP(w, r) }))
	defer server.Close()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.(*net.TCPConn).SetReadBuffer(1024); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := io.WriteString(conn, "GET "+streamPath+" HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		if time.Since(start) < 24*time.Second {
			t.Fatal("stream ended before write deadline")
		}
	case <-time.After(35 * time.Second):
		t.Fatal("blocked stream failed to release")
	}
}

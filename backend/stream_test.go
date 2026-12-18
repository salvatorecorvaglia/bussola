package main

import (
	"bussola/internal/api"
	"bussola/internal/explorer"
	"bussola/internal/ledger"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const streamPath = "/api/v1/dashboard/stream"
const streamRetry = "retry: 3500\n\n"

func openStream(t *testing.T, h http.Handler, w http.ResponseWriter, path string) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequestWithContext(ctx, "GET", path, nil)
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(w, req) }()
	return func() { cancel(); <-done }
}

func streamHandler(s explorer.Service) http.Handler {
	return api.New(map[string]explorer.Service{"mainnet": s}, 1000)
}

type handshake struct {
	flushed bool
	header  http.Header
}
type streamRecorder struct {
	*httptest.ResponseRecorder
	mu      sync.Mutex
	initial handshake
}

func newRecorder() *streamRecorder { return &streamRecorder{ResponseRecorder: httptest.NewRecorder()} }
func (w *streamRecorder) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ResponseRecorder.Write(p)
}
func (w *streamRecorder) WriteString(p string) (int, error) { return w.Write([]byte(p)) }
func (w *streamRecorder) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ResponseRecorder.Flush()
	w.initial = handshake{w.Flushed, w.Header().Clone()}
}
func (w *streamRecorder) handshake() handshake { w.mu.Lock(); defer w.mu.Unlock(); return w.initial }
func (w *streamRecorder) snapshot() string     { w.mu.Lock(); defer w.mu.Unlock(); return w.Body.String() }

// Read the recorder only after all writers have blocked in the simulated clock.
func streamRounds(t *testing.T, w *streamRecorder) string {
	t.Helper()
	synctest.Wait()
	var rounds []string
	for _, line := range strings.Split(w.snapshot(), "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var msg struct{ Round string }
			if err := json.Unmarshal([]byte(data), &msg); err != nil {
				t.Fatal(err)
			}
			rounds = append(rounds, msg.Round)
		}
	}
	return strings.Join(rounds, ",")
}

func TestStreamSharedPolling(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var polls atomic.Int32
		h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				polls.Add(1)
			}
			return newFeed(int(polls.Load()), 1).read(path)
		}))
		first, second := newRecorder(), newRecorder()
		stopFirst := openStream(t, h, first, streamPath)
		defer stopFirst()
		if got := streamRounds(t, first); got != "1" {
			t.Fatalf("first frame %q", got)
		}
		if !first.handshake().flushed || first.handshake().header.Get("Content-Type") != "text/event-stream" || first.handshake().header.Get("X-Accel-Buffering") != "no" || !strings.HasPrefix(first.snapshot(), streamRetry+"data: ") {
			t.Fatal("invalid SSE handshake")
		}
		stopSecond := openStream(t, h, second, streamPath+"?network=mainnet")
		defer stopSecond()
		if got := streamRounds(t, second); got != "1" || polls.Load() != 1 {
			t.Fatalf("late subscriber got %q with %d polls", got, polls.Load())
		}
		time.Sleep(3500 * time.Millisecond)
		if streamRounds(t, first) != "1,2" || streamRounds(t, second) != "1,2" {
			t.Fatal("clients did not share the second poll")
		}
		stopFirst()
		synctest.Wait()
		time.Sleep(3500 * time.Millisecond)
		if streamRounds(t, first) != "1,2" || streamRounds(t, second) != "1,2,3" {
			t.Fatal("disconnect affected wrong client")
		}
		stopSecond()
		synctest.Wait()
		time.Sleep(20 * time.Second)
		if polls.Load() != 3 {
			t.Fatal("polling continued without subscribers")
		}
		next := newRecorder()
		defer openStream(t, h, next, streamPath)()
		if got := streamRounds(t, next); got != "4" {
			t.Fatalf("replayed previous generation: %q", got)
		}
	})
}

func TestStreamUnavailableRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var offline atomic.Bool
		offline.Store(true)
		h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if offline.Load() {
				return nil, 503
			}
			return newFeed(9, 1).read(path)
		}))
		w := newRecorder()
		defer openStream(t, h, w, streamPath)()
		synctest.Wait()
		if w.snapshot() != streamRetry+"event: unavailable\ndata: {}\n\n" {
			t.Fatalf("unexpected failure event %q", w.snapshot())
		}
		offline.Store(false)
		time.Sleep(3500 * time.Millisecond)
		if got := streamRounds(t, w); got != ",9" {
			t.Fatalf("missing recovery frame %q", got)
		}
	})
}

func TestStreamHeartbeatAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var canceled atomic.Bool
		h := streamHandler(dashboardService(func(ctx context.Context, _ string) (ledger.Record, int) {
			<-ctx.Done()
			canceled.Store(ctx.Err() == context.Canceled)
			return nil, 504
		}))
		w := newRecorder()
		stop := openStream(t, h, w, streamPath)
		defer stop()
		synctest.Wait()
		time.Sleep(10*time.Second - time.Nanosecond)
		synctest.Wait()
		if w.snapshot() != streamRetry {
			t.Fatal("early heartbeat")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if w.snapshot() != streamRetry+": keepalive\n\n" {
			t.Fatalf("heartbeat: %q", w.snapshot())
		}
		stop()
		synctest.Wait()
		if !canceled.Load() {
			t.Fatal("in-flight request not canceled on final disconnect")
		}
	})
}

type slowStream struct {
	*streamRecorder
	release chan struct{}
}

func (w *slowStream) Write(p []byte) (int, error) {
	if strings.HasPrefix(string(p), "data: ") {
		<-w.release
	}
	return w.streamRecorder.Write(p)
}

func TestStreamSlowSubscriber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var round int
		h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				round++
			}
			return newFeed(round, 1).read(path)
		}))
		slow := &slowStream{newRecorder(), make(chan struct{})}
		defer openStream(t, h, slow, streamPath)()
		synctest.Wait()
		fast := newRecorder()
		defer openStream(t, h, fast, streamPath)()
		synctest.Wait()
		for range 3 {
			time.Sleep(3500 * time.Millisecond)
			synctest.Wait()
		}
		close(slow.release)
		if got := streamRounds(t, fast); got != "1,2,3,4" {
			t.Errorf("fast subscriber got %q", got)
		}
		if got := streamRounds(t, slow.streamRecorder); got != "1,4" {
			t.Errorf("queued stale frames: %q", got)
		}
	})
}

func TestStreamCapacity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := streamHandler(dashboardService(func(ctx context.Context, _ string) (ledger.Record, int) { <-ctx.Done(); return nil, 504 }))
		var stops []context.CancelFunc
		defer func() {
			for _, stop := range stops {
				stop()
			}
		}()
		for range 512 {
			stops = append(stops, openStream(t, h, newRecorder(), streamPath))
		}
		synctest.Wait()
		w := newRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", streamPath, nil))
		var body ledger.Record
		if w.Code != 503 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body["code"] != float64(503) || body["error"] != "stream capacity reached" {
			t.Fatalf("unexpected overload response %d %s", w.Code, w.snapshot())
		}
		stops[0]()
		synctest.Wait()
		replacement := newRecorder()
		defer openStream(t, h, replacement, streamPath)()
		synctest.Wait()
		if replacement.snapshot() != streamRetry {
			t.Error("disconnected slot not reclaimed")
		}
	})
}

type brokenStream struct {
	*httptest.ResponseRecorder
	failAt int
	writes int
}

func (w *brokenStream) Write(p []byte) (int, error) {
	w.writes++
	if w.writes == w.failAt {
		return 0, io.ErrClosedPipe
	}
	return w.ResponseRecorder.Write(p)
}

func TestStreamWriteFailure(t *testing.T) {
	for _, stage := range []string{"retry", "data", "heartbeat"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var active atomic.Int32
				h := streamHandler(dashboardService(func(ctx context.Context, _ string) (ledger.Record, int) {
					active.Add(1)
					defer active.Add(-1)
					if stage == "heartbeat" {
						<-ctx.Done()
					}
					return nil, 503
				}))
				w := &brokenStream{ResponseRecorder: httptest.NewRecorder(), failAt: 2}
				if stage == "retry" {
					w.failAt = 1
				}
				done := make(chan struct{})
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				go func() { defer close(done); h.ServeHTTP(w, httptest.NewRequestWithContext(ctx, "GET", streamPath, nil)) }()
				synctest.Wait()
				if stage == "heartbeat" {
					time.Sleep(10 * time.Second)
					synctest.Wait()
				}
				select {
				case <-done:
				default:
					t.Fatal("handler stayed open after failed write")
				}
				if active.Load() != 0 || w.writes != w.failAt {
					t.Fatal("stream cleanup failed")
				}
			})
		})
	}
}

func TestCompactStreamCompatibility(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var polls atomic.Int32
		f := newFeed(7, 1)
		h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if path == "/v2/status" {
				polls.Add(1)
			}
			if path == "/v2/blocks/7" {
				tx := ledger.Record{"id": strings.Repeat("A", 52), "sender": zeroAddress, "tx-type": "pay", "confirmed-round": "7", "application-transaction": ledger.Record{"application-id": "9007199254740993", "application-args": []any{"private"}}, "note": strings.Repeat("x", 8192), "inner-txns": []any{ledger.Record{"tx-type": "pay"}}}
				return ledger.Record{"transactions": []any{tx}}, 200
			}
			return f.read(path)
		}))
		compact, full := newRecorder(), newRecorder()
		defer openStream(t, h, compact, streamPath+"?view=compact")()
		synctest.Wait()
		defer openStream(t, h, full, streamPath)()
		synctest.Wait()
		small, large := compact.snapshot(), full.snapshot()
		t.Logf("compact=%d full=%d", len(small), len(large))
		if !strings.Contains(small, "9007199254740993") || strings.Contains(small, "private") || polls.Load() != 1 || !strings.Contains(large, "inner-txns") || strings.Contains(small, "inner-txns") || len(small) >= len(large)/4 {
			t.Fatal("stream projection or shared polling failed")
		}
		for _, field := range []string{"id", "sender", "tx-type", "operation", "confirmed-round"} {
			if !strings.Contains(small, `"`+field+`"`) {
				t.Fatal(field)
			}
		}
		apiRequest(t, h, "GET", "dashboard/stream?view=bad", "", 400)
	})
}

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
	go h.ServeHTTP(w, req)
	return cancel
}

func streamHandler(s explorer.Service) http.Handler {
	return api.New(map[string]explorer.Service{"mainnet": s}, false, 1000)
}

// Read the recorder only after all writers have blocked in the simulated clock.
func streamRounds(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	synctest.Wait()
	var rounds []string
	for _, line := range strings.Split(w.Body.String(), "\n") {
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
		first, second := httptest.NewRecorder(), httptest.NewRecorder()
		stopFirst := openStream(t, h, first, streamPath)
		defer stopFirst()
		if got := streamRounds(t, first); got != "1" {
			t.Fatalf("first frame %q", got)
		}
		if !first.Flushed || first.Header().Get("Content-Type") != "text/event-stream" || first.Header().Get("X-Accel-Buffering") != "no" || !strings.HasPrefix(first.Body.String(), streamRetry+"data: ") {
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
		next := httptest.NewRecorder()
		defer openStream(t, h, next, streamPath)()
		if got := streamRounds(t, next); got != "4" {
			t.Fatalf("replayed previous generation: %q", got)
		}
	})
}

func TestStreamUnavailableRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		offline := true
		h := streamHandler(dashboardService(func(_ context.Context, path string) (ledger.Record, int) {
			if offline {
				return nil, 503
			}
			return newFeed(9, 1).read(path)
		}))
		w := httptest.NewRecorder()
		defer openStream(t, h, w, streamPath)()
		synctest.Wait()
		if w.Body.String() != streamRetry+"event: unavailable\ndata: {}\n\n" {
			t.Fatalf("unexpected failure event %q", w.Body.String())
		}
		offline = false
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
		w := httptest.NewRecorder()
		stop := openStream(t, h, w, streamPath)
		defer stop()
		synctest.Wait()
		time.Sleep(10*time.Second - time.Nanosecond)
		synctest.Wait()
		if w.Body.String() != streamRetry {
			t.Fatal("early heartbeat")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if w.Body.String() != streamRetry+": keepalive\n\n" {
			t.Fatalf("heartbeat: %q", w.Body.String())
		}
		stop()
		synctest.Wait()
		if !canceled.Load() {
			t.Fatal("in-flight request not canceled on final disconnect")
		}
	})
}

type slowStream struct {
	*httptest.ResponseRecorder
	release chan struct{}
}

func (w *slowStream) Write(p []byte) (int, error) {
	if strings.HasPrefix(string(p), "data: ") {
		<-w.release
	}
	return w.ResponseRecorder.Write(p)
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
		slow := &slowStream{httptest.NewRecorder(), make(chan struct{})}
		defer openStream(t, h, slow, streamPath)()
		synctest.Wait()
		fast := httptest.NewRecorder()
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
		if got := streamRounds(t, slow.ResponseRecorder); got != "1,4" {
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
			stops = append(stops, openStream(t, h, httptest.NewRecorder(), streamPath))
		}
		synctest.Wait()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", streamPath, nil))
		var body ledger.Record
		if w.Code != 503 || json.Unmarshal(w.Body.Bytes(), &body) != nil || body["code"] != float64(503) || body["error"] != "stream capacity reached" {
			t.Fatalf("unexpected overload response %d %s", w.Code, w.Body.String())
		}
		stops[0]()
		synctest.Wait()
		replacement := httptest.NewRecorder()
		defer openStream(t, h, replacement, streamPath)()
		synctest.Wait()
		if replacement.Body.String() != streamRetry {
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

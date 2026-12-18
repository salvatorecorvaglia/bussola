package cache_test

import (
	"bussola/internal/cache"
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCacheSharedLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := cache.New()
		var calls atomic.Int32
		release := make(chan struct{})
		load := func() ([]byte, int) { calls.Add(1); <-release; return []byte("shared"), 200 }
		get := func(ctx context.Context) int {
			data, status := store.Get(ctx, "key", time.Minute, load)
			if status == 200 && string(data) != "shared" {
				t.Errorf("unexpected value %q", data)
			}
			return status
		}
		results := make(chan int, 16)
		go func() { results <- get(t.Context()) }()
		synctest.Wait()
		for range 15 {
			go func() { results <- get(t.Context()) }()
		}
		ctx, cancel := context.WithCancel(t.Context())
		canceled := make(chan int, 1)
		go func() { canceled <- get(ctx) }()
		synctest.Wait()
		cancel()
		if got := <-canceled; got != 504 {
			t.Errorf("canceled waiter got %d", got)
		}
		if _, status := store.Get(t.Context(), "other", 0, func() ([]byte, int) { return nil, 404 }); status != 404 {
			t.Error("unrelated key blocked or shared result")
		}
		close(release)
		for range 16 {
			if got := <-results; got != 200 {
				t.Errorf("waiter got %d", got)
			}
		}
		if calls.Load() != 1 {
			t.Errorf("loaded %d times", calls.Load())
		}
	})
}

func TestCacheLeaderCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := cache.New()
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			store.Get(ctx, "key", time.Minute, func() ([]byte, int) { <-ctx.Done(); return nil, 504 })
		}()
		synctest.Wait()
		done := make(chan string, 1)
		go func() {
			data, status := store.Get(t.Context(), "key", time.Minute, func() ([]byte, int) { return []byte("retry"), 200 })
			if status != 200 {
				t.Errorf("retry status %d", status)
			}
			done <- string(data)
		}()
		synctest.Wait()
		cancel()
		if got := <-done; got != "retry" {
			t.Errorf("got %q", got)
		}
	})
}

func TestCacheExpiryAndAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := cache.New()
		calls := 0
		check := func(key string, ttl time.Duration, status, want int) {
			t.Helper()
			data, code := store.Get(t.Context(), key, ttl, func() ([]byte, int) { calls++; return []byte(strconv.Itoa(calls)), status })
			if code != status || calls != want || string(data) != strconv.Itoa(want) {
				t.Fatalf("%s: code=%d calls=%d data=%q, want load %d", key, code, calls, data, want)
			}
		}
		check("ttl", time.Second, 200, 1)
		time.Sleep(time.Second - time.Nanosecond)
		check("ttl", time.Second, 200, 1)
		time.Sleep(time.Nanosecond)
		check("ttl", time.Second, 200, 2)
		check("zero", 0, 200, 3)
		check("zero", 0, 200, 4)
		check("error", time.Minute, 502, 5)
		check("error", time.Minute, 200, 6)
	})
}

func TestCacheEviction(t *testing.T) {
	store := cache.New()
	check := func(key string, value []byte, wantMiss bool) {
		t.Helper()
		miss := false
		data, status := store.Get(t.Context(), key, time.Hour, func() ([]byte, int) { miss = true; return value, 200 })
		if status != 200 || miss != wantMiss || len(data) != len(value) {
			t.Fatalf("%s: miss=%v want %v, size=%d status=%d", key, miss, wantMiss, len(data), status)
		}
	}
	small := []byte("x")
	for i := range 1024 {
		check(strconv.Itoa(i), small, true)
	}
	check("0", small, false)
	check("1024", small, true)
	check("0", small, false)
	check("1", small, true)
	// Reuse immutable bytes to test the logical size limit.
	store = cache.New()
	buf := make([]byte, (64<<20)+1)
	half := buf[: (32<<20)-1 : (32<<20)-1]
	check("a", half, true)
	check("b", half, true)
	check("a", half, false)
	check("oversize", buf, true)
	check("oversize", buf, true)
	check("small", small, true)
	check("a", half, false)
	check("b", half, true)
}

func TestCacheAlreadyCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	data, status := cache.New().Get(ctx, "key", time.Minute, func() ([]byte, int) {
		t.Fatal("started a load for a canceled caller")
		return nil, 200
	})
	if data != nil || status != 504 {
		t.Fatalf("got %q status %d", data, status)
	}
}

func TestConcurrentCacheEviction(t *testing.T) {
	store := cache.New()
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Go(func() {
			for i := range 3000 {
				key := strconv.Itoa((i + worker*401) % 2048)
				data, status := store.Get(t.Context(), key, time.Minute, func() ([]byte, int) { return []byte(key), 200 })
				if status != 200 || string(data) != key {
					t.Errorf("%s returned %q (%d)", key, data, status)
					return
				}
			}
		})
	}
	workers.Wait()
}

func TestSweepReclaimsExpiredEntriesBeforeEviction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := cache.New()
		load := func() ([]byte, int) { return []byte("value"), 200 }
		store.Get(t.Context(), "long-lived", time.Hour, load)
		for i := range 1023 {
			store.Get(t.Context(), strconv.Itoa(i), time.Second, load)
		}
		time.Sleep(time.Second)
		store.Get(t.Context(), "new", time.Hour, load)
		store.Get(t.Context(), "long-lived", time.Hour, func() ([]byte, int) { t.Fatal("evicted a valid entry before an expired one"); return nil, 500 })
	})
}

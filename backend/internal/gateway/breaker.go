package gateway

import (
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Each provider permits one recovery probe after an exponentially increasing pause.
// Generation numbers prevent late responses from closing a newer circuit.
type breaker struct {
	mu         sync.Mutex
	generation uint64
	failures   int
	until      time.Time
	probing    bool
}

func (b *breaker) allow(now time.Time) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.probing || now.Before(b.until) {
		return 0, false
	}
	b.probing = !b.until.IsZero()
	return b.generation, true
}

func (b *breaker) finish(gen uint64, now time.Time, status int, delay time.Duration, canceled bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if gen != b.generation {
		return
	}
	b.probing = false
	if canceled {
		return
	}
	if status < 500 && status != 429 {
		b.failures = 0
		b.until = time.Time{}
		return
	}
	b.failures++
	if status == 429 {
		b.failures = max(3, b.failures)
	}
	if b.failures >= 3 {
		b.generation++
		pause := min(time.Minute, 5*time.Second<<min(4, b.failures-3))
		b.until = now.Add(min(time.Minute, max(delay, pause)))
	}
}

func retryDelay(raw string, now time.Time) time.Duration {
	if n, err := strconv.ParseUint(raw, 10, 32); err == nil {
		return time.Duration(n) * time.Second
	}
	if date, err := http.ParseTime(raw); err == nil {
		return date.Sub(now)
	}
	return 0
}

package api

import (
	"net"
	"sync"
	"time"
)

type bucket struct {
	tokens  float64
	updated time.Time
}
type limiter struct {
	mu      sync.Mutex
	clients map[string]bucket
	rate    float64
	swept   time.Time
}

func newLimiter(rate int) *limiter {
	if rate == 0 {
		rate = 30
	}
	return &limiter{rate: float64(rate), clients: make(map[string]bucket)}
}

// Only the direct peer is trusted. Forwarding headers are not identity.
func (l *limiter) allow(addr string, now time.Time) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.swept) > time.Minute {
		for k, v := range l.clients {
			if now.Sub(v.updated) > time.Minute {
				delete(l.clients, k)
			}
		}
		l.swept = now
	}
	b, ok := l.clients[host]
	if !ok {
		if len(l.clients) >= 16384 {
			return false
		}
		b.tokens = l.rate
	} else {
		b.tokens = min(l.rate, b.tokens+max(0, now.Sub(b.updated).Seconds())*l.rate)
	}
	if b.tokens < 1 {
		return false
	}
	l.clients[host] = bucket{b.tokens - 1, now}
	return true
}

package explorer

import (
	"bussola/internal/ledger"
	"sync"
)

const metricWindow = 20

// Validated rounds are strictly increasing. A span of exactly 20 over 21
// rows is therefore contiguous. Only endpoint counters and times affect rates.
type metricKey struct {
	Round, Start, End, Before, After uint64
	HasCounters                      bool
}
type metricCache struct {
	mu     sync.Mutex
	key    metricKey
	result Metrics
}

func (m Metrics) clone() Metrics {
	if m.Seconds != nil {
		m.Seconds = new(*m.Seconds)
	}
	if m.TPS != nil {
		m.TPS = new(*m.TPS)
	}
	return m
}
func (cache *metricCache) calculate(headers []ledger.BlockHeader) Metrics {
	if len(headers) <= metricWindow {
		return Metrics{}
	}
	last := headers[len(headers)-1]
	first := headers[len(headers)-1-metricWindow]
	if last.Timestamp <= first.Timestamp || last.Round-first.Round != metricWindow {
		return Metrics{}
	}
	key := metricKey{last.Round, first.Timestamp, last.Timestamp, first.Counter, last.Counter, first.HasCounter && last.HasCounter}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.key != key {
		elapsed := float64(key.End - key.Start)
		cache.result = Metrics{Seconds: new(elapsed / metricWindow)}
		if key.HasCounters && key.After >= key.Before {
			cache.result.TPS = new(float64(key.After-key.Before) / elapsed)
		}
		cache.key = key
	}
	return cache.result.clone()
}

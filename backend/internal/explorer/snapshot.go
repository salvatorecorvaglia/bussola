package explorer

import (
	"bussola/internal/ledger"
	"maps"
	"slices"
	"sync"
	"time"
)

type snapshot struct {
	mu                     sync.Mutex
	data                   *Dashboard
	at                     time.Time
	highest, completeRound uint64
}

// A cached snapshot may outlive its request and be read concurrently by
// streams and HTTP requests. Never share mutable provider extensions.
func copyField(value any) any {
	switch v := value.(type) {
	case ledger.Record:
		out := maps.Clone(v)
		for key, item := range out {
			out[key] = copyField(item)
		}
		return out
	case []any:
		out := slices.Clone(v)
		for i, item := range out {
			out[i] = copyField(item)
		}
		return out
	case []string:
		return slices.Clone(v)
	}
	return value
}
func (data *Dashboard) clone() *Dashboard {
	copy := *data
	if data.Stake != nil {
		copy.Stake = new(*data.Stake)
	}
	copy.Metrics = data.Metrics.clone()
	copy.Blocks = copyField(data.Blocks).([]any)
	copy.Transactions = copyField(data.Transactions).([]any)
	copy.Warnings = slices.Clone(data.Warnings)
	return &copy
}

func (s *snapshot) resolve(data *Dashboard, err error, started, now time.Time) (*Dashboard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var round uint64
	if data != nil {
		round, _ = ledger.CheckedUint(data.Round)
		if round < s.highest {
			data, err = nil, InvalidData
		}
	}
	retryable := err == RateLimited || err == InvalidData || err == Unavailable || err == TimedOut
	if err == nil && data.Warning == "" && data.Stake != nil {
		if round > s.highest || started.After(s.at) {
			s.completeRound, s.data, s.at = round, data.clone(), started
		}
	} else if (retryable || data != nil && data.Degraded) && s.data != nil && s.completeRound == s.highest && now.Sub(s.at) <= 30*time.Second {
		cached := s.data.clone()
		cached.Stale = true
		cached.AsOf = s.at.UTC().Format(time.RFC3339)
		cached.warn("Upstream unavailable. Showing cached activity from " + s.at.UTC().Format("15:04:05 UTC"))
		if data != nil {
			cached.Warnings = append(cached.Warnings, data.Warnings...)
		}
		return cached, nil
	}
	if err == nil {
		s.highest = max(round, s.highest)
	}
	return data, err
}

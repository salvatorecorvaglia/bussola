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
	var complete *Dashboard
	if err == nil && data.Warning == "" && data.Stake != nil {
		complete = data.clone()
	}
	s.mu.Lock()
	var round uint64
	if data != nil {
		round, _ = ledger.CheckedUint(data.Round)
		if round < s.highest {
			data, err = nil, InvalidData
		}
	}
	retryable := err == RateLimited || err == InvalidData || err == Unavailable || err == TimedOut
	if err == nil && complete != nil {
		if round > s.highest || started.After(s.at) {
			s.completeRound, s.data, s.at = round, complete, started
		}
	} else if (retryable || data != nil && data.Degraded) && s.data != nil && s.completeRound == s.highest && now.Sub(s.at) <= 30*time.Second {
		// Published snapshots are immutable. Copy after releasing the lock.
		saved, at := s.data, s.at
		s.mu.Unlock()
		cached := saved.clone()
		cached.Stale = true
		cached.AsOf = at.UTC().Format(time.RFC3339)
		cached.warn("Upstream unavailable. Showing cached activity from " + at.UTC().Format("15:04:05 UTC"))
		if data != nil {
			cached.Warnings = append(cached.Warnings, data.Warnings...)
		}
		return cached, nil
	}
	if err == nil {
		s.highest = max(round, s.highest)
	}
	s.mu.Unlock()
	return data, err
}

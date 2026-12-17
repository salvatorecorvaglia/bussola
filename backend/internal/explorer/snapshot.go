package explorer

import (
	"bussola/internal/ledger"
	"maps"
	"sync"
	"time"
)

type snapshot struct {
	mu   sync.Mutex
	data ledger.Record
	at   time.Time
}

func (s *snapshot) resolve(data ledger.Record, code int, started, now time.Time) (ledger.Record, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code == 200 && data["stake"] != nil && data["warning"] == nil && data["round"] != nil {
		if started.After(s.at) {
			s.data = maps.Clone(data)
			s.at = started
		}
	} else if (code == 429 || code >= 500 || code == 200 && data["degraded"] == true) && s.data != nil && now.Sub(s.at) <= 30*time.Second {
		cached := maps.Clone(s.data)
		cached["stale"] = true
		cached["asOf"] = s.at.UTC().Format(time.RFC3339)
		cached["warning"] = "Upstream unavailable. Showing cached activity from " + s.at.UTC().Format("15:04:05 UTC")
		warnings, _ := data["warnings"].([]string)
		cached["warnings"] = append([]string{ledger.Text(cached["warning"])}, warnings...)
		return cached, 200
	}
	return data, code
}

package explorer

// Failure identifies an explorer outcome independently of its HTTP representation.
type Failure string

func (f Failure) Error() string { return string(f) }

const (
	InvalidRequest Failure = "invalid request"
	NotFound       Failure = "record not found"
	RateLimited    Failure = "provider rate limited"
	InvalidData    Failure = "invalid provider data"
	Unavailable    Failure = "network unavailable"
	TimedOut       Failure = "request timed out"
)

// The provider interface and byte cache still report transport statuses.
func providerError(status int) error {
	switch status {
	case 200:
		return nil
	case 400:
		return InvalidRequest
	case 404:
		return NotFound
	case 429:
		return RateLimited
	case 503:
		return Unavailable
	case 504:
		return TimedOut
	default:
		return InvalidData
	}
}

type Readiness struct {
	Ready   bool   `json:"ready"`
	Network string `json:"network"`
}

type Metrics struct {
	Seconds *float64 `json:"seconds,omitempty"`
	TPS     *float64 `json:"tps,omitempty"`
}

type Dashboard struct {
	Round   string  `json:"round"`
	Stake   *string `json:"stake"`
	Indexed string  `json:"indexed,omitempty"`
	Metrics
	Blocks       []any    `json:"blocks,omitempty"`
	Transactions []any    `json:"transactions"`
	Warning      string   `json:"warning,omitempty"`
	Warnings     []string `json:"warnings,omitempty"`
	Degraded     bool     `json:"degraded,omitempty"`
	Stale        bool     `json:"stale,omitempty"`
	AsOf         string   `json:"asOf,omitempty"`
}

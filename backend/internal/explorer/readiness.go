package explorer

import (
	"bussola/internal/ledger"
	"context"
	"time"
)

func (service Service) Ready(ctx context.Context) (*Readiness, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	status, err := service.get(ctx, algod, "/v2/status", liveTTL)
	round, valid := ledger.CheckedUint(status["last-round"])
	catchup, present := ledger.CheckedUint(status["catchup-time"])
	if err != nil || !valid || !present || catchup != 0 {
		return nil, Unavailable
	}
	idx, err := service.get(ctx, indexer, "/health", liveTTL)
	indexed, valid := ledger.CheckedUint(idx["round"])
	if err != nil || !valid || idx["is-migrating"] != false || idx["db-available"] != true || round > indexed && round-indexed > 40 {
		return nil, Unavailable
	}
	return &Readiness{Ready: true, Network: service.network}, nil
}

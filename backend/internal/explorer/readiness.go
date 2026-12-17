package explorer

import (
	"bussola/internal/ledger"
	"context"
	"time"
)

func (n Service) Ready(ctx context.Context) (ledger.Record, int) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	status, c := n.get(ctx, "ALGOD", "/v2/status", 3)
	round, valid := ledger.CheckedUint(status["last-round"])
	catchup, present := ledger.CheckedUint(status["catchup-time"])
	if c != 200 || !valid || !present || catchup != 0 {
		return nil, 503
	}
	idx, c := n.get(ctx, "INDEXER", "/health", 3)
	indexed, valid := ledger.CheckedUint(idx["round"])
	if c != 200 || !valid || idx["is-migrating"] != false || idx["db-available"] != true || round > indexed && round-indexed > 40 {
		return nil, 503
	}
	return ledger.Record{"ready": true, "network": n.network}, 200
}

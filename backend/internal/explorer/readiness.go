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
	node, _ := ledger.ParseNodeStatus(status)
	if err != nil || !node.Ready {
		return nil, Unavailable
	}
	idx, err := service.get(ctx, indexer, "/health", liveTTL)
	index, _ := ledger.ParseIndexerHealth(idx)
	if err != nil || !index.Ready || node.Round > index.Round && node.Round-index.Round > 40 {
		return nil, Unavailable
	}
	return &Readiness{Ready: true, Network: service.network}, nil
}

package explorer

import (
	"bussola/internal/ledger"
	"context"
	"encoding/json"
	"net/url"
	"sort"
)

func (service Service) group(ctx context.Context, groupID string) (ledger.Record, error) {
	var fresh ledger.Record
	data, status := service.groups.Get(ctx, groupID, blockTTL, func() ([]byte, int) {
		v, status := service.groupPages(ctx, groupID)
		if status != 200 {
			return nil, status
		}
		body, err := json.Marshal(v)
		if err != nil {
			return nil, 502
		}
		fresh = v
		return body, 200
	})
	if err := providerError(status); err != nil {
		return nil, err
	}
	if fresh != nil {
		return fresh, nil
	}
	var v ledger.Record
	if json.Unmarshal(data, &v) != nil {
		return nil, InvalidData
	}
	return v, nil
}

const maxGroupSize = 16

func (service Service) groupPages(ctx context.Context, groupID string) (ledger.Record, int) {
	base := "/v2/transactions?group-id=" + url.QueryEscape(groupID)
	path := base
	seen := map[string]bool{}
	type member struct {
		transaction ledger.Record
		offset      uint64
	}
	ids := map[string]bool{}
	var members []member
	var result ledger.Record
	for {
		if ctx.Err() != nil {
			return nil, 504
		}
		// Individual pages can change as indexing catches up. Cache only the assembled group.
		page, status := service.source.Get(ctx, service.network, string(indexer), path, 0)
		if status != 200 {
			return nil, status
		}
		cursor, ok := page["next-token"].(string)
		if _, exists := page["next-token"]; exists && !ok {
			return nil, 502
		}
		rows := ledger.List(page["transactions"])
		if len(rows) == 0 {
			if result == nil && cursor == "" {
				return nil, 404
			}
			return nil, 502
		}
		if len(members)+len(rows) > maxGroupSize {
			return nil, 502
		}
		if result == nil {
			result = page
			delete(result, "orderUnknown")
		}
		for _, raw := range rows {
			t := ledger.Object(raw)
			id, _ := t["id"].(string)
			if t["group"] != groupID || ids[id] {
				return nil, 502
			}
			if id != "" {
				ids[id] = true
			}
			offset, known := ledger.CheckedUint(t["intra-round-offset"])
			members = append(members, member{t, offset})
			if !known {
				result["orderUnknown"] = true
			}
			service.signatures.Explain(t)
		}

		if cursor == "" {
			break
		}
		if seen[cursor] || len(cursor) > ledger.MaxCursor || len(members) == maxGroupSize {
			return nil, 502
		}
		seen[cursor] = true
		path = base + "&next=" + url.QueryEscape(cursor)
	}
	delete(result, "next-token")
	if result["orderUnknown"] != true {
		sort.SliceStable(members, func(i, j int) bool { return members[i].offset < members[j].offset })
	}
	transactions := make([]any, len(members))
	for i, m := range members {
		transactions[i] = m.transaction
	}
	result["transactions"] = transactions
	return result, 200
}

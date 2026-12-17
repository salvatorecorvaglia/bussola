package explorer

import (
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"context"
	"encoding/base64"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"time"
)

type Source interface {
	Get(context.Context, string, string, string, int) (ledger.Record, int)
}
type Service struct {
	snapshot   *snapshot
	source     Source
	network    string
	signatures decoder.Signatures
}

func New(source Source, network string, signatures decoder.Signatures) Service {
	return Service{&snapshot{}, source, network, signatures}
}

func (n Service) get(ctx context.Context, kind, path string, ttl int) (ledger.Record, int) {
	return n.source.Get(ctx, n.network, kind, path, ttl)
}

func (n Service) transactions(ctx context.Context, path string, ttl int) (ledger.Record, int) {
	record, code := n.get(ctx, "INDEXER", path, ttl)
	if code == 200 {
		for _, item := range ledger.List(record["transactions"]) {
			n.signatures.Explain(ledger.Object(item))
		}
	}
	return record, code
}

type Lookup struct {
	Resource, ID, Collection, Type, Cursor string
}

func (n Service) Lookup(ctx context.Context, q Lookup) (ledger.Record, int) {
	id := q.ID
	if len(id) > 253 || len(q.Cursor) > ledger.MaxCursor {
		return nil, 400
	}
	path := "/v2/" + q.Resource + "/" + id
	switch q.Resource {
	case "nfd":
		if !namePattern.MatchString(id) {
			return nil, 400
		}
		v, c := n.get(ctx, "NFD", "/nfd/"+id, 300)
		if c != 200 {
			return nil, c
		}
		a := ledger.Text(v["depositAccount"])
		if status := ledger.Resolution(id, v, time.Now()); status != 200 {
			return nil, status
		}
		return ledger.Record{"address": a}, 200
	case "groups":
		b, e := base64.RawURLEncoding.DecodeString(id)
		if e != nil || len(b) != 32 || base64.RawURLEncoding.EncodeToString(b) != id {
			return nil, 400
		}
		g := base64.StdEncoding.EncodeToString(b)
		v, c := n.transactions(ctx, "/v2/transactions?group-id="+url.QueryEscape(g), 3600)
		if c != 200 {
			return nil, c
		}
		ts := ledger.List(v["transactions"])
		if len(ts) == 0 {
			return nil, 404
		}
		for _, t := range ts {
			if ledger.Object(t)["group"] != g {
				return nil, 502
			}
		}
		sort.SliceStable(ts, func(i, j int) bool {
			return ledger.Uint(ledger.Object(ts[i])["intra-round-offset"]) < ledger.Uint(ledger.Object(ts[j])["intra-round-offset"])
		})
		return v, c
	case "transactions":
		if !decoder.Valid(id, false) {
			return nil, 400
		}
		v, c := n.get(ctx, "INDEXER", path, 3600)
		n.signatures.Explain(ledger.Object(v["transaction"]))
		return v, c
	case "accounts":
		return n.account(ctx, id, path, q)
	case "assets", "applications", "blocks":
		number, err := strconv.ParseUint(id, 10, 64)
		if len(id) > 20 || err != nil {
			return nil, 400
		}
		path = "/v2/" + q.Resource + "/" + strconv.FormatUint(number, 10)
		if q.Resource == "blocks" {
			return n.transactions(ctx, path, 3600)
		}
		return n.get(ctx, "INDEXER", path, 60)
	}
	return nil, 404
}

var namePattern = regexp.MustCompile("^[a-z0-9]+([.][a-z0-9]+)*[.]algo$")

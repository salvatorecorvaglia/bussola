package explorer

import (
	"bussola/internal/cache"
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"context"
	"encoding/base64"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"sync/atomic"
	"time"
)

type Source interface {
	Get(context.Context, string, string, string, int) (ledger.Record, int)
}
type provider string

const (
	algod         provider = "ALGOD"
	indexer       provider = "INDEXER"
	nfd           provider = "NFD"
	liveTTL                = 3 * time.Second
	historyTTL             = 15 * time.Second
	metadataTTL            = time.Minute
	resolutionTTL          = 5 * time.Minute
	blockTTL               = time.Hour
)

type Service struct {
	metrics       *metricCache
	activity      *cache.Store
	metadataRetry *atomic.Int64
	metadataSlots chan struct{}
	snapshot      *snapshot
	source        Source
	network       string
	signatures    decoder.Signatures
}

func New(source Source, network string, signatures decoder.Signatures) Service {
	return Service{
		source: source, network: network, signatures: signatures,
		metrics: new(metricCache), snapshot: &snapshot{}, activity: cache.WithBudget(2 << 20),
		metadataRetry: new(atomic.Int64), metadataSlots: make(chan struct{}, 3),
	}
}

func (service Service) get(ctx context.Context, kind provider, path string, ttl time.Duration) (ledger.Record, error) {
	record, status := service.source.Get(ctx, service.network, string(kind), path, int(ttl/time.Second))
	return record, providerError(status)
}

func (service Service) transactions(ctx context.Context, path string, ttl time.Duration) (ledger.Record, error) {
	record, err := service.get(ctx, indexer, path, ttl)
	if err == nil {
		for _, item := range ledger.List(record["transactions"]) {
			service.signatures.Explain(ledger.Object(item))
		}
	}
	return record, err
}

type Lookup struct {
	Resource, ID, Collection, Type, Cursor string
}

func (service Service) Lookup(ctx context.Context, q Lookup) (ledger.Record, error) {
	id := q.ID
	if len(id) > 253 || len(q.Cursor) > ledger.MaxCursor {
		return nil, InvalidRequest
	}
	path := "/v2/" + q.Resource + "/" + id
	switch q.Resource {
	case "nfd":
		if !namePattern.MatchString(id) {
			return nil, InvalidRequest
		}
		v, err := service.get(ctx, nfd, "/nfd/"+id, resolutionTTL)
		if err != nil {
			return nil, err
		}
		a := ledger.Text(v["depositAccount"])
		if err := providerError(ledger.Resolution(id, v, time.Now())); err != nil {
			return nil, err
		}
		return ledger.Record{"address": a}, nil
	case "groups":
		b, e := base64.RawURLEncoding.DecodeString(id)
		if e != nil || len(b) != 32 || base64.RawURLEncoding.EncodeToString(b) != id {
			return nil, InvalidRequest
		}
		g := base64.StdEncoding.EncodeToString(b)
		v, err := service.transactions(ctx, "/v2/transactions?group-id="+url.QueryEscape(g), blockTTL)
		if err != nil {
			return nil, err
		}
		ts := ledger.List(v["transactions"])
		if len(ts) == 0 {
			return nil, NotFound
		}
		delete(v, "orderUnknown")
		for _, t := range ts {
			if _, ok := ledger.CheckedUint(ledger.Object(t)["intra-round-offset"]); !ok {
				v["orderUnknown"] = true
			}
			if ledger.Object(t)["group"] != g {
				return nil, InvalidData
			}
		}
		if v["orderUnknown"] == true {
			return v, err
		}
		sort.SliceStable(ts, func(i, j int) bool {
			a, _ := ledger.CheckedUint(ledger.Object(ts[i])["intra-round-offset"])
			b, _ := ledger.CheckedUint(ledger.Object(ts[j])["intra-round-offset"])
			return a < b
		})
		return v, err
	case "transactions":
		if !ledger.Identifier(id, false) {
			return nil, InvalidRequest
		}
		v, err := service.get(ctx, indexer, path, blockTTL)
		service.signatures.Explain(ledger.Object(v["transaction"]))
		return v, err
	case "accounts":
		return service.account(ctx, id, path, q)
	case "assets", "applications", "blocks":
		number, err := strconv.ParseUint(id, 10, 64)
		if len(id) > 20 || err != nil {
			return nil, InvalidRequest
		}
		path = "/v2/" + q.Resource + "/" + strconv.FormatUint(number, 10)
		if q.Resource == "blocks" {
			return service.transactions(ctx, path, blockTTL)
		}
		return service.get(ctx, indexer, path, metadataTTL)
	}
	return nil, NotFound
}

var namePattern = regexp.MustCompile("^[a-z0-9]+([.][a-z0-9]+)*[.]algo$")

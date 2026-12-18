package ledger

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

func reference(r Record, key string, address bool) bool {
	value, ok := r[key].(string)
	return ok && Identifier(value, address)
}
func optionalText(r Record, keys ...string) bool {
	for _, key := range keys {
		if value, ok := r[key]; ok {
			if _, ok := value.(string); !ok {
				return false
			}
		}
	}
	return true
}

func numeric(r Record, key string) bool { _, ok := CheckedUint(r[key]); return ok }
func text(r Record, key string) bool    { s, ok := r[key].(string); return ok && s != "" }
func Header(h Record) bool {
	_, ok := ParseHeader(h)
	return ok
}
func rows(r Record, key string, valid func(Record) bool) bool {
	value, exists := r[key]
	if !exists {
		return false
	}
	if value == nil {
		return true
	}
	list, ok := value.([]any)
	for _, item := range list {
		if !valid(Object(item)) {
			return false
		}
	}
	return ok
}
func validABI(t Record) bool {
	raw, present := t["abi"]
	if !present {
		return true
	}
	abi := Object(raw)
	values, ok := abi["values"]
	if !ok || !text(abi, "signature") {
		return false
	}
	if values == nil {
		return true
	}
	return stringsOnly(values)
}
func stringsOnly(value any) bool {
	list, ok := value.([]any)
	if !ok {
		return false
	}
	for _, item := range list {
		if _, ok := item.(string); !ok {
			return false
		}
	}
	return true
}

// Repeated addresses are common in account history and asset opt-ins.
// Remember just the last verified address for this response, including
// inner transactions. Never cache failures or share state between requests.
type transactionValidator struct{ lastAddress string }

func (v *transactionValidator) address(value string) bool {
	if value == "" {
		return false
	}
	if value == v.lastAddress {
		return true
	}
	if !Identifier(value, true) {
		return false
	}
	v.lastAddress = value
	return true
}

func (v *transactionValidator) optionalAddress(fields Record, key string) bool {
	raw, present := fields[key]
	if !present {
		return true
	}
	value, _ := raw.(string)
	return v.address(value)
}

func (v *transactionValidator) transaction(t Record, depth int) bool {
	tx := ViewTransaction(t)
	if depth > 32 || !v.address(tx.Sender) || tx.Kind == "" ||
		!validABI(t) || !optionalText(t, "operation", "group") || !optionalID(t) || depth == 0 && t["id"] == nil ||
		!v.optionalAddress(t, "rekey-to") || !v.optionalAddress(tx.Payment, "close-remainder-to") ||
		!v.optionalAddress(tx.Transfer, "sender") || !v.optionalAddress(tx.Transfer, "close-to") ||
		!v.optionalAddress(tx.Payment, "receiver") || !v.optionalAddress(tx.Transfer, "receiver") {
		return false
	}
	for _, key := range []string{"created-asset-index", "created-application-index", "fee", "confirmed-round", "intra-round-offset"} {
		if !optionalNumber(t, key) {
			return false
		}
	}
	for _, part := range []struct {
		key    string
		fields Record
	}{
		{"asset-config-transaction", tx.Config}, {"application-transaction", tx.Call},
		{"asset-transfer-transaction", tx.Transfer}, {"payment-transaction", tx.Payment},
	} {
		if _, exists := t[part.key]; exists && part.fields == nil {
			return false
		}
	}
	if !optionalNumber(tx.Config, "asset-id") || !optionalNumber(tx.Call, "application-id") ||
		!optionalNumber(tx.Payment, "amount") || !optionalNumber(tx.Transfer, "amount") || !optionalNumber(tx.Transfer, "asset-id") {
		return false
	}
	if args, exists := tx.Call["application-args"]; exists && !stringsOnly(args) {
		return false
	}
	_, nested := t["inner-txns"]
	return !nested || t["inner-txns"] != nil && rows(t, "inner-txns", func(child Record) bool { return v.transaction(child, depth+1) })
}
func (v *transactionValidator) top(t Record) bool { return v.transaction(t, 0) }
func asset(a Record) bool {
	p := Object(a["params"])
	d, ok := CheckedUint(p["decimals"])
	return numeric(a, "index") && reference(p, "creator", true) && optionalText(p, "name", "unit-name") && numeric(p, "total") && ok && d <= 19
}
func application(a Record) bool {
	return optionalText(Object(a["params"]), "approval-program", "clear-state-program") && numeric(a, "id") && reference(Object(a["params"]), "creator", true)
}

// Compare decimal identifiers by value so leading zeros remain valid.
func sameID(requested string, actual any) bool {
	want, valid := CheckedUint(requested)
	got, ok := CheckedUint(actual)
	return valid && ok && want == got
}

// Validate before cache admission. Unknown provider extensions remain intact.
func Valid(path string, r Record) bool {
	path, query, _ := strings.Cut(path, "?")
	if name, ok := strings.CutPrefix(path, "/nfd/"); ok {
		return Resolution(name, r, time.Now()) == 200
	}
	var transactions transactionValidator
	parts := strings.Split(path, "/")
	switch path {
	case "/v2/status":
		_, valid := ParseNodeStatus(r)
		return valid
	case "/v2/ledger/supply":
		return numeric(r, "online-money")
	case "/health":
		_, valid := ParseIndexerHealth(r)
		return valid
	case "/v2/block-headers":
		params, err := url.ParseQuery(query)
		if err != nil {
			return false
		}
		window := HeaderWindow{Max: ^uint64(0), Limit: MaxHeaders}
		for key, bound := range map[string]*uint64{"min-round": &window.Min, "max-round": &window.Max, "limit": &window.Limit} {
			if params.Has(key) {
				*bound, err = strconv.ParseUint(params.Get(key), 10, 64)
				if err != nil {
					return false
				}
			}
		}
		_, ok := window.Parse(r)
		return ok
	case "/v2/transactions":
		params, err := url.ParseQuery(query)
		group := params.Get("group-id")
		return err == nil && optionalText(r, "next-token") && len(Text(r["next-token"])) <= MaxCursor && rows(r, "transactions", func(t Record) bool { return transactions.top(t) && (group == "" || t["group"] == group) })
	}
	if len(parts) < 4 || parts[1] != "v2" {
		return r != nil
	}
	switch parts[2] {
	case "blocks":
		return sameID(parts[3], r["round"]) && Header(r) && (r["transactions"] == nil || rows(r, "transactions", transactions.top))
	case "transactions":
		tx := Object(r["transaction"])
		return transactions.top(tx) && tx["id"] == parts[3]
	case "assets":
		a := Object(r["asset"])
		return asset(a) && sameID(parts[3], a["index"])
	case "applications":
		app := Object(r["application"])
		return application(app) && sameID(parts[3], app["id"])
	case "accounts":
		if len(parts) == 4 {
			return optionalText(r, "status") && optionalNumber(r, "min-balance") && optionalAddress(r, "auth-addr") && reference(r, "address", true) && r["address"] == parts[3] && numeric(r, "amount")
		}
		if !optionalNumber(r, "current-round") || !optionalText(r, "next-token") || len(Text(r["next-token"])) > MaxCursor {
			return false
		}
		switch parts[4] {
		case "assets":
			return rows(r, "assets", func(h Record) bool { return numeric(h, "asset-id") && numeric(h, "amount") })
		case "created-assets":
			return rows(r, "assets", asset)
		case "created-applications":
			return rows(r, "applications", application)
		case "transactions":
			return rows(r, "transactions", transactions.top)
		}
	}
	return true
}

const MaxCursor = 2048

func optionalAddress(r Record, k string) bool { _, ok := r[k]; return !ok || reference(r, k, true) }
func optionalNumber(r Record, k string) bool  { _, ok := r[k]; return !ok || numeric(r, k) }
func optionalID(r Record) bool                { _, ok := r["id"]; return !ok || reference(r, "id", false) }
func Resolution(name string, r Record, now time.Time) int {
	if r["name"] != name {
		return 502
	}
	if r["state"] != "owned" || r["expired"] == true {
		return 404
	}
	if flag, exists := r["expired"]; exists && flag != false {
		return 502
	}
	if raw, exists := r["timeExpires"]; exists {
		expiry, err := time.Parse(time.RFC3339, Text(raw))
		if err != nil {
			return 502
		}
		if !expiry.After(now) {
			return 404
		}
	} else if r["expired"] != false {
		return 502
	}
	if !Identifier(Text(r["depositAccount"]), true) {
		return 404
	}
	return 200
}

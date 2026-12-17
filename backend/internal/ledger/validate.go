package ledger

import (
	"net/url"
	"regexp"
	"strings"
	"time"
)

var address = regexp.MustCompile("^[A-Z2-7]{58}$")
var txid = regexp.MustCompile("^[A-Z2-7]{52}$")

func matches(r Record, key string, re *regexp.Regexp) bool {
	value, ok := r[key].(string)
	return ok && re.MatchString(value)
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
	return optionalAddress(h, "proposer") && optionalNumber(h, "count") && numeric(h, "round") && numeric(h, "timestamp") && optionalNumber(h, "txn-counter")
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
func transaction(t Record, depth int) bool {
	if depth > 32 || !matches(t, "sender", address) || !text(t, "tx-type") ||
		!validABI(t) || !optionalText(t, "operation", "group") || !optionalID(t) || depth == 0 && t["id"] == nil ||
		!optionalAddress(Object(t["payment-transaction"]), "receiver") ||
		!optionalAddress(Object(t["asset-transfer-transaction"]), "receiver") {
		return false
	}
	for _, key := range []string{"fee", "confirmed-round", "intra-round-offset"} {
		if !optionalNumber(t, key) {
			return false
		}
	}
	for _, key := range []string{"application-transaction", "asset-transfer-transaction", "payment-transaction"} {
		if _, exists := t[key]; exists && Object(t[key]) == nil {
			return false
		}
	}
	for _, pair := range [][2]string{{"application-transaction", "application-id"}, {"payment-transaction", "amount"}, {"asset-transfer-transaction", "amount"}, {"asset-transfer-transaction", "asset-id"}} {
		obj := Object(t[pair[0]])
		if !optionalNumber(obj, pair[1]) {
			return false
		}
	}
	if args, exists := Object(t["application-transaction"])["application-args"]; exists && !stringsOnly(args) {
		return false
	}
	_, nested := t["inner-txns"]
	return !nested || t["inner-txns"] != nil && rows(t, "inner-txns", func(child Record) bool { return transaction(child, depth+1) })
}
func top(t Record) bool { return transaction(t, 0) }
func asset(a Record) bool {
	p := Object(a["params"])
	d, ok := CheckedUint(p["decimals"])
	return numeric(a, "index") && matches(p, "creator", address) && optionalText(p, "name", "unit-name") && numeric(p, "total") && ok && d <= 19
}
func application(a Record) bool {
	return optionalText(Object(a["params"]), "approval-program", "clear-state-program") && numeric(a, "id") && matches(Object(a["params"]), "creator", address)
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
	parts := strings.Split(path, "/")
	switch path {
	case "/v2/status":
		return numeric(r, "last-round")
	case "/v2/ledger/supply":
		return numeric(r, "online-money")
	case "/health":
		return numeric(r, "round")
	case "/v2/block-headers":
		key := "blocks"
		if r[key] == nil {
			key = "block-headers"
		}
		return rows(r, key, Header)
	case "/v2/transactions":
		params, err := url.ParseQuery(query)
		group := params.Get("group-id")
		return err == nil && rows(r, "transactions", func(t Record) bool { return top(t) && (group == "" || t["group"] == group) })
	}
	if len(parts) < 4 || parts[1] != "v2" {
		return r != nil
	}
	switch parts[2] {
	case "blocks":
		return sameID(parts[3], r["round"]) && Header(r) && (r["transactions"] == nil || rows(r, "transactions", top))
	case "transactions":
		tx := Object(r["transaction"])
		return top(tx) && tx["id"] == parts[3]
	case "assets":
		a := Object(r["asset"])
		return asset(a) && sameID(parts[3], a["index"])
	case "applications":
		app := Object(r["application"])
		return application(app) && sameID(parts[3], app["id"])
	case "accounts":
		if len(parts) == 4 {
			return optionalText(r, "status") && optionalNumber(r, "min-balance") && optionalAddress(r, "auth-addr") && matches(r, "address", address) && r["address"] == parts[3] && numeric(r, "amount")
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
			return rows(r, "transactions", top)
		}
	}
	return true
}

const MaxCursor = 2048

func optionalAddress(r Record, k string) bool { _, ok := r[k]; return !ok || matches(r, k, address) }
func optionalNumber(r Record, k string) bool  { _, ok := r[k]; return !ok || numeric(r, k) }
func optionalID(r Record) bool                { _, ok := r["id"]; return !ok || matches(r, "id", txid) }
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

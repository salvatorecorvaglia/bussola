package ledger

import (
	"regexp"
	"strings"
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
	return numeric(h, "round") && numeric(h, "timestamp") && (h["txn-counter"] == nil || numeric(h, "txn-counter"))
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
func transaction(t Record, depth int) bool {
	if depth > 32 || !matches(t, "sender", address) || !text(t, "tx-type") || depth == 0 && !matches(t, "id", txid) || !optionalText(t, "operation", "group") {
		return false
	}
	for _, key := range []string{"fee", "confirmed-round", "intra-round-offset"} {
		if t[key] != nil && !numeric(t, key) {
			return false
		}
	}
	for _, key := range []string{"application-transaction", "asset-transfer-transaction", "payment-transaction"} {
		if t[key] != nil && Object(t[key]) == nil {
			return false
		}
	}
	for _, pair := range [][2]string{{"application-transaction", "application-id"}, {"payment-transaction", "amount"}, {"asset-transfer-transaction", "amount"}, {"asset-transfer-transaction", "asset-id"}} {
		obj := Object(t[pair[0]])
		if obj[pair[1]] != nil && !numeric(obj, pair[1]) {
			return false
		}
	}
	if args := Object(t["application-transaction"])["application-args"]; args != nil {
		list, ok := args.([]any)
		if !ok {
			return false
		}
		for _, arg := range list {
			if _, ok := arg.(string); !ok {
				return false
			}
		}
	}
	return t["inner-txns"] == nil || rows(t, "inner-txns", func(child Record) bool { return transaction(child, depth+1) })
}
func top(t Record) bool { return transaction(t, 0) }
func asset(a Record) bool {
	p := Object(a["params"])
	d, ok := CheckedUint(p["decimals"])
	return numeric(a, "index") && matches(p, "creator", address) && optionalText(p, "name", "unit-name") && numeric(p, "total") && ok && d <= 19
}
func application(a Record) bool {
	return numeric(a, "id") && matches(Object(a["params"]), "creator", address)
}

// Compare decimal identifiers by value so leading zeros remain valid.
func sameID(requested string, actual any) bool {
	want, valid := CheckedUint(requested)
	got, ok := CheckedUint(actual)
	return valid && ok && want == got
}

// Validate before cache admission. Unknown provider extensions remain intact.
func Valid(path string, r Record) bool {
	path, _, _ = strings.Cut(path, "?")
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
		return rows(r, "transactions", top)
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
			return matches(r, "address", address) && r["address"] == parts[3] && numeric(r, "amount")
		}
		if !optionalText(r, "next-token") {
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

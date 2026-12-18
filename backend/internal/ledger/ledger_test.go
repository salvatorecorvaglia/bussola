package ledger_test

import (
	"bussola/internal/ledger"
	"strings"
	"testing"
)

func TestLedgerTransactionDepth(t *testing.T) {
	tx := ledger.Record{"sender": zeroAddress, "tx-type": "pay"}
	for depth := 0; depth <= 33; depth++ {
		tx["id"] = strings.Repeat("A", 52)
		if ledger.Valid("/v2/transactions?limit=1", ledger.Record{"transactions": []any{tx}}) != (depth <= 32) {
			t.Fatalf("incorrect depth limit at %d", depth)
		}
		delete(tx, "id")
		tx = ledger.Record{"sender": zeroAddress, "tx-type": "pay", "inner-txns": []any{tx}}
	}
}

func TestLedgerRows(t *testing.T) {
	path := "/v2/accounts/example/assets?limit=25"
	for _, tc := range []struct {
		body  ledger.Record
		valid bool
	}{
		{ledger.Record{}, false}, {ledger.Record{"assets": nil}, true}, {ledger.Record{"assets": []any{}}, true},
		{ledger.Record{"assets": "invalid"}, false}, {ledger.Record{"assets": []any{nil}}, false},
		{ledger.Record{"assets": []any{}, "next-token": 1}, false},
		{ledger.Record{"assets": []any{ledger.Record{"asset-id": "1", "amount": "-1"}}}, false},
		{ledger.Record{"assets": []any{ledger.Record{"asset-id": "1", "amount": "18446744073709551615", "extension": true}}}, true},
	} {
		if ledger.Valid(path, tc.body) != tc.valid {
			t.Errorf("unexpected validation for %#v", tc.body)
		}
	}
}

func TestHeaderWindowBounds(t *testing.T) {
	window := ledger.HeaderWindow{Min: 7, Max: 8, Limit: 2}
	for _, record := range []ledger.Record{{}, {"block-headers": nil}, {"blocks": "bad"}, {"blocks": []any{nil, nil, nil}}} {
		headers, ok := window.Parse(record)
		_, nullable := record["block-headers"]
		if len(headers) != 0 || ok != nullable {
			t.Fatal(record, headers, ok)
		}
	}
	for _, query := range []string{"min-round=bad", "limit=-1", "max-round=%GG"} {
		if ledger.Valid("/v2/block-headers?"+query, ledger.Record{"blocks": []any{}}) {
			t.Error("accepted invalid bounds", query)
		}
	}
}

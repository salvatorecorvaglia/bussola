package main

import (
	"bussola/internal/ledger"
	"strings"
	"testing"
)

func TestUnsignedAmounts(t *testing.T) {
	for s, want := range map[string]uint64{"0": 0, "0007": 7, "9007199254740993": 9007199254740993, "18446744073709551615": ^uint64(0)} {
		if got, ok := ledger.CheckedUint(s); !ok || got != want {
			t.Errorf("%q: got %d, valid=%v", s, got, ok)
		}
	}
	for _, v := range []any{"18446744073709551616", "-1", "1.5", "1e3", " 5", "", nil, 1.0, true} {
		if _, ok := ledger.CheckedUint(v); ok {
			t.Errorf("accepted %#v", v)
		}
	}
}

func TestLedgerTransactionDepth(t *testing.T) {
	tx := ledger.Record{"sender": strings.Repeat("A", 58), "tx-type": "pay"}
	for depth := 0; depth <= 33; depth++ {
		tx["id"] = strings.Repeat("A", 52)
		if ledger.Valid("/v2/transactions?limit=1", ledger.Record{"transactions": []any{tx}}) != (depth <= 32) {
			t.Fatalf("incorrect depth limit at %d", depth)
		}
		delete(tx, "id")
		tx = ledger.Record{"sender": strings.Repeat("A", 58), "tx-type": "pay", "inner-txns": []any{tx}}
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

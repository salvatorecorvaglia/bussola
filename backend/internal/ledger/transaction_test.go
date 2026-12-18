package ledger_test

import (
	"bussola/internal/ledger"
	"testing"
)

func TestTransactionProjection(t *testing.T) {
	const maxID = "18446744073709551615"
	for _, tc := range []struct{ kind, field, key, assigned string }{
		{"appl", "application-transaction", "application-id", "created-application-index"},
		{"acfg", "asset-config-transaction", "asset-id", "created-asset-index"},
		{"axfer", "asset-transfer-transaction", "asset-id", ""},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			fields := ledger.Record{tc.key: maxID, "extension": "retained"}
			tx := ledger.ViewTransaction(ledger.Record{"tx-type": tc.kind, tc.field: fields, "extension": true})
			summary := tx.Summary()
			compact := ledger.Object(summary[tc.field])
			if len(compact) != 1 || compact[tc.key] != maxID || summary["extension"] != nil || tx.Resource().ID != maxID {
				t.Fatal(summary)
			}
			compact[tc.key] = "1"
			if fields[tc.key] != maxID || fields["extension"] != "retained" {
				t.Fatal("projection aliased or mutated fields")
			}
			if tc.assigned != "" {
				fields[tc.key] = "0"
				tx.Fields[tc.assigned] = maxID
				if ref := tx.Resource(); !ref.Creation || ref.ID != maxID || ledger.ViewTransaction(tx.Summary()).Resource() != ref {
					t.Fatal(ref)
				}
			}
		})
	}
	if ref := ledger.ViewTransaction(ledger.Record{"tx-type": "pay"}).Resource(); ref != (ledger.ResourceReference{}) {
		t.Fatal(ref)
	}
}

func TestAddressValidationAcrossRows(t *testing.T) {
	for _, bad := range []any{"", nil, 42, zeroAddress[:56] + "AA"} {
		transfer := ledger.Record{"receiver": zeroAddress}
		tx := ledger.Record{"id": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "sender": zeroAddress, "tx-type": "axfer", "asset-transfer-transaction": transfer}
		block := ledger.Record{"round": "1", "timestamp": "2", "transactions": []any{tx, tx}}
		if !ledger.Valid("/v2/blocks/1", block) {
			t.Fatal("valid self-transfer rejected")
		}
		transfer["receiver"] = bad
		if ledger.Valid("/v2/blocks/1", block) {
			t.Fatalf("invalid receiver %v accepted", bad)
		}
		transfer["receiver"] = zeroAddress
		tx["inner-txns"] = []any{ledger.Record{"sender": bad, "tx-type": "pay"}}
		if ledger.Valid("/v2/blocks/1", block) {
			t.Fatalf("invalid inner sender %v accepted", bad)
		}
	}
}

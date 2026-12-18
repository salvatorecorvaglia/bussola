package decoder_test

import (
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"crypto/sha512"
	"encoding/base64"
	"testing"
)

const zeroAddress = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAY5HFKQ"

func TestOperations(t *testing.T) {
	for _, tc := range []struct {
		transfer ledger.Record
		want     string
	}{
		{ledger.Record{"receiver": "A", "amount": "0"}, "Asset opt-in"},
		{ledger.Record{"receiver": "B", "amount": "0"}, "Asset transfer"},
		{ledger.Record{"receiver": "A", "amount": "1"}, "Asset transfer"},
		{ledger.Record{"close-to": "B"}, "Asset close-out"},
		{ledger.Record{"sender": "C", "close-to": "B"}, "Asset clawback and close-out"},
	} {
		child := ledger.Record{"tx-type": "axfer", "sender": "A", "asset-transfer-transaction": tc.transfer}
		parent := ledger.Record{"tx-type": "pay", "payment-transaction": ledger.Record{"close-remainder-to": "B"}, "rekey-to": "D", "inner-txns": []any{child}}
		decoder.Signatures{}.Explain(parent)
		if parent["operation"] != "ALGO payment and close account and rekey" || child["operation"] != tc.want {
			t.Errorf("unexpected operation: %v", parent)
		}
	}
}

func TestABIVectors(t *testing.T) {
	for _, tc := range []struct{ sig, selector, arg, want string }{
		{"flag(bool)void", "wa0Rlw==", "gA==", "true"},
		{"flag(bool)void", "wa0Rlw==", "AA==", "false"},
		{"echo(string)void", "7D/fZQ==", "AALDqQ==", "é"},
		{"addr(address)void", "Sbe+ww==", base64.StdEncoding.EncodeToString(make([]byte, 32)), zeroAddress},
		{"blob(byte[])void", "buTsHQ==", "AAL/AA==", "ff00"},
	} {
		got, err := decoder.Decode(tc.sig, []string{tc.selector, tc.arg})
		if err != nil {
			t.Fatal(err)
		}
		values := got.Values
		if got.Signature != tc.sig || len(values) != 1 || values[0] != tc.want {
			t.Errorf("%s: got %v (%v)", tc.sig, got, err)
		}
	}
	for _, args := range [][]string{nil, {"wa0Rlw=="}, {"bad", "AA=="}, {"wa0Rlw==", "AQ=="}, {"wa0Rlw==", "!"}, {"zIWeCQ==", "AA=="}} {
		if v, c := decoder.Decode("flag(bool)void", args); c != decoder.ErrArgumentMismatch || v != nil {
			t.Errorf("accepted %v", args)
		}
	}
	for _, arg := range []string{"AAHDqQ==", "AAH/", "AA=="} {
		if _, c := decoder.Decode("echo(string)void", []string{"7D/fZQ==", arg}); c != decoder.ErrArgumentMismatch {
			t.Errorf("accepted malformed string %s", arg)
		}
	}
}

func TestDerivedOperations(t *testing.T) {
	for _, sig := range []string{"bad name()void", "ok()uint7", "ok()uint520", "ok()void!", "x(()void"} {
		hash := sha512.Sum512_256([]byte(sig))
		if _, err := decoder.Decode(sig, []string{base64.StdEncoding.EncodeToString(hash[:4])}); err != decoder.ErrArgumentMismatch {
			t.Fatal(sig)
		}
	}
	child := ledger.Record{"tx-type": "appl", "application-transaction": ledger.Record{"application-id": "42", "application-args": []any{"wa0Rlw==", "gA=="}}}
	for kind, want := range map[string]string{"hb": "Heartbeat", "stpf": "State proof", "acfg": "Asset creation", "appl": "Application creation"} {
		tx := ledger.Record{"tx-type": kind, "operation": "spoof", "abi": ledger.Record{}, "inner-txns": []any{child}}
		if kind == "acfg" {
			tx["created-asset-index"] = "101"
		}
		if kind == "appl" {
			tx["created-application-index"] = "102"
		}
		decoder.Signatures{"42": {"flag(bool)void"}}.Explain(tx)
		if tx["abi"] != nil || tx["operation"] != want || ledger.Object(child["abi"])["signature"] != "flag(bool)void" {
			t.Fatal(tx)
		}
	}
}

func TestSignatureAndDecoderAgree(t *testing.T) {
	for _, tc := range []struct {
		signature string
		valid     bool
		args      []string
	}{
		{"ping()void", true, nil},
		{"refs(account,asset,application,byte)void", true, []string{"AA==", "AQ==", "Ag==", "Aw=="}},
		{"bad(void)void", false, []string{"AA=="}},
		{"bad(uint7)void", false, []string{"AA=="}},
		{"overflow(byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte,byte)void", false, nil},
	} {
		hash := sha512.Sum512_256([]byte(tc.signature))
		args := append([]string{base64.StdEncoding.EncodeToString(hash[:4])}, tc.args...)
		_, err := decoder.Decode(tc.signature, args)
		if decoder.ValidSignature(tc.signature) != tc.valid || (err == nil) != tc.valid {
			t.Error(tc.signature, err)
		}
	}
}

package main

import (
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
	"testing"
)

const zeroAddress = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAY5HFKQ"

func TestIdentifiers(t *testing.T) {
	tx := strings.Repeat("A", 52)
	for _, tc := range []struct {
		id             string
		address, valid bool
	}{
		{zeroAddress, true, true}, {zeroAddress[:56] + "AA", true, false}, {strings.ToLower(zeroAddress), true, false},
		{tx, false, true}, {tx, true, false}, {tx[:51] + "B", false, false}, {zeroAddress, false, false},
	} {
		if ledger.Identifier(tc.id, tc.address) != tc.valid {
			t.Errorf("unexpected validation for %q in address mode %v", tc.id, tc.address)
		}
	}
}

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

func FuzzABIUint64(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 32, 0, 0, 0, 0, 0, 1})
	f.Add([]byte{255, 255, 255, 255, 255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, b []byte) {
		result, err := decoder.Decode("read(uint64)void", []string{"zIWeCQ==", base64.StdEncoding.EncodeToString(b)})
		if len(b) != 8 {
			if err != decoder.ErrArgumentMismatch || result != nil {
				t.Fatalf("accepted %d bytes", len(b))
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		values := result.Values
		if len(values) != 1 || values[0] != strconv.FormatUint(binary.BigEndian.Uint64(b), 10) {
			t.Fatalf("wrong decode for %x: %v", b, result)
		}
	})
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

func FuzzCanonicalIdentifiers(f *testing.F) {
	f.Add(zeroAddress)
	f.Add(strings.Repeat("A", 51) + "Q")
	f.Add(strings.Repeat("A", 51) + "B")
	f.Add(zeroAddress[:57] + "R")
	f.Fuzz(func(t *testing.T, id string) {
		if len(id) > 58 {
			return
		}
		codec := base32.StdEncoding.WithPadding(base32.NoPadding)
		raw, err := codec.DecodeString(id)
		for _, address := range []bool{false, true} {
			valid := err == nil && len(raw) == 32 && codec.EncodeToString(raw) == id
			if address {
				valid = err == nil && len(raw) == 36 && ledger.Address(raw[:32]) == id
			}
			if ledger.Identifier(id, address) != valid {
				t.Fatalf("round-trip mismatch %q", id)
			}
		}
	})
}

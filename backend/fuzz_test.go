package main

import (
	"bussola/internal/decoder"
	"bussola/internal/ledger"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"strconv"
	"strings"
	"testing"
)

const zeroAddress = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAY5HFKQ"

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

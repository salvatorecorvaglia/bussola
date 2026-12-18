package ledger_test

import (
	"bussola/internal/ledger"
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

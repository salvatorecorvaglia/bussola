package ledger_test

import (
	"bussola/internal/ledger"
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

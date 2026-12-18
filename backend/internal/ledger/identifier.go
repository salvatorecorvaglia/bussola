package ledger

import (
	"bytes"
	"crypto/sha512"
	"encoding/base32"
	"strings"
)

func Address(key []byte) string {
	if len(key) != 32 {
		return ""
	}
	h := sha512.Sum512_256(key)
	var raw [36]byte
	copy(raw[:], key)
	copy(raw[32:], h[28:])
	return b32.EncodeToString(raw[:])
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func Identifier(id string, address bool) bool {
	if address && len(id) != 58 || !address && len(id) != 52 {
		return false
	}
	// A 32-byte transaction ID ends in one significant bit, an address
	// in three. Check unused padding bits and reject line breaks
	// even though the standard decoder ignores them.
	const addressEnd = "AEIMQUY4"
	if !address {
		return (id[51] == 'A' || id[51] == 'Q') && canonicalAlphabet(id)
	}
	if !strings.ContainsRune(addressEnd, rune(id[57])) || !canonicalAlphabet(id) {
		return false
	}
	var raw [36]byte
	n, err := b32.Decode(raw[:], []byte(id))
	if err != nil || n != len(raw) {
		return false
	}
	h := sha512.Sum512_256(raw[:32])
	return bytes.Equal(h[28:], raw[32:])
}

func canonicalAlphabet(id string) bool {
	for i := range len(id) {
		c := id[i]
		if !(c >= 'A' && c <= 'Z' || c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

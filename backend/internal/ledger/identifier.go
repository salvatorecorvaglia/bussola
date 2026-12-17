package ledger

import (
	"bytes"
	"crypto/sha512"
	"encoding/base32"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func Identifier(id string, address bool) bool {
	b, e := b32.DecodeString(id)
	if e != nil || b32.EncodeToString(b) != id {
		return false
	}
	if !address {
		return len(b) == 32
	}
	if len(b) != 36 {
		return false
	}
	h := sha512.Sum512_256(b[:32])
	return bytes.Equal(h[28:], b[32:])
}

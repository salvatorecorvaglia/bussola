package decoder

import (
	"bussola/internal/ledger"
	"bytes"
	"crypto/sha512"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func Valid(id string, address bool) bool {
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

var operations = map[string]string{"pay": "ALGO payment", "acfg": "Asset configuration", "afrz": "Asset freeze change", "keyreg": "Participation registration", "appl": "Application call"}

type Signatures map[string][]string

func (n Signatures) Explain(t ledger.Record) {
	if t == nil {
		return
	}
	label := operations[ledger.Text(t["tx-type"])]
	if t["tx-type"] == "axfer" {
		a := ledger.Object(t["asset-transfer-transaction"])
		label = "Asset transfer"
		if a["sender"] != nil {
			label = "Asset clawback"
			if a["close-to"] != nil {
				label += " and close-out"
			}
		} else if a["close-to"] != nil {
			label = "Asset close-out"
		} else if amount, ok := ledger.CheckedUint(a["amount"]); ok && amount == 0 && t["sender"] != nil && a["receiver"] == t["sender"] {
			label = "Asset opt-in"
		}
	}
	if ledger.Object(t["payment-transaction"])["close-remainder-to"] != nil {
		label += " and close account"
	}

	if a := ledger.Object(t["application-transaction"]); a != nil {
		if id, ok := ledger.CheckedUint(a["application-id"]); ok && id == 0 {
			label = "Application creation"
		}
		var args []string
		for _, arg := range ledger.List(a["application-args"]) {
			args = append(args, ledger.Text(arg))
		}
		for _, sig := range n[ledger.Text(a["application-id"])] {
			if v, c := Decode(sig, args); c == 200 {
				t["abi"] = v
				break
			}
		}
	}
	if t["rekey-to"] != nil {
		label += " and rekey"
	}
	t["operation"] = label
	for _, child := range ledger.List(t["inner-txns"]) {
		n.Explain(ledger.Object(child))
	}
}

func Decode(sig string, args []string) (ledger.Record, int) {
	i, j := strings.Index(sig, "("), strings.LastIndex(sig, ")")
	if i < 1 || j < i || j == len(sig)-1 || len(args) == 0 {
		return nil, 400
	}
	hash := sha512.Sum512_256([]byte(sig))
	selector, e := base64.StdEncoding.DecodeString(args[0])
	if e != nil || !bytes.Equal(hash[:4], selector) {
		return nil, 400
	}
	var types, values []string
	if j > i+1 {
		types = strings.Split(sig[i+1:j], ",")
	}
	if len(types) != len(args)-1 {
		return nil, 400
	}
	for k, t := range types {
		b, e := base64.StdEncoding.DecodeString(args[k+1])
		if e != nil {
			return nil, 400
		}
		switch {
		case strings.HasPrefix(t, "uint") && len(b) > 0 && len(b) <= 64 && t == "uint"+ledger.Text(len(b)*8):
			values = append(values, new(big.Int).SetBytes(b).String())
		case t == "address" && len(b) == 32:
			h := sha512.Sum512_256(b)
			values = append(values, b32.EncodeToString(append(b, h[28:]...)))
		case t == "bool" && len(b) == 1 && (b[0] == 0 || b[0] == 128):
			values = append(values, ledger.Text(b[0] == 128))
		case t == "string" && len(b) >= 2 && int(binary.BigEndian.Uint16(b)) == len(b)-2 && utf8.Valid(b[2:]):
			values = append(values, string(b[2:]))
		case t == "byte[]" && len(b) >= 2 && int(binary.BigEndian.Uint16(b)) == len(b)-2:
			values = append(values, fmt.Sprintf("%x", b[2:]))
		case (t == "account" || t == "asset" || t == "application" || t == "byte") && len(b) == 1:
			values = append(values, t+" "+ledger.Text(b[0]))
		default:
			return nil, 400
		}
	}
	return ledger.Record{"signature": sig, "values": values}, 200
}

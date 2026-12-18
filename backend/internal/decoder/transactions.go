package decoder

import (
	"bussola/internal/ledger"
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var methodName = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")

func validReturn(t string) bool {
	switch t {
	case "void", "byte", "bool", "address", "byte[]", "string":
		return true
	}
	bits, e := strconv.Atoi(strings.TrimPrefix(t, "uint"))
	return e == nil && bits >= 8 && bits <= 512 && bits%8 == 0 && t == "uint"+strconv.Itoa(bits)
}

var operations = map[string]string{"hb": "Heartbeat", "stpf": "State proof", "pay": "ALGO payment", "acfg": "Asset configuration", "afrz": "Asset freeze change", "keyreg": "Participation registration", "appl": "Application call"}

type Signatures map[string][]string

func (n Signatures) Explain(t ledger.Record) {
	if t == nil {
		return
	}
	delete(t, "abi")
	label := operations[ledger.Text(t["tx-type"])]
	if t["tx-type"] == "appl" && t["created-application-index"] != nil {
		label = "Application creation"
	}
	if t["tx-type"] == "acfg" {
		a := ledger.Object(t["asset-config-transaction"])
		if id, _ := ledger.CheckedUint(a["asset-id"]); id == 0 && (a != nil || t["created-asset-index"] != nil) {
			label = "Asset creation"
		}
	}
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

	if a := ledger.Object(t["application-transaction"]); t["tx-type"] == "appl" && a != nil {
		if id, _ := ledger.CheckedUint(a["application-id"]); id == 0 {
			label = "Application creation"
		}
		if signatures := n[ledger.Text(a["application-id"])]; len(signatures) > 0 {
			raw := ledger.List(a["application-args"])
			args := make([]string, len(raw))
			for i, value := range raw {
				args[i] = ledger.Text(value)
			}
			for _, signature := range signatures {
				if result, err := Decode(signature, args); err == nil {
					// Keep extension trees in the same representation as cached JSON.
					t["abi"] = ledger.Record{"signature": result.Signature, "values": result.Values}
					break
				}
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

type ABIResult struct {
	Signature string   `json:"signature"`
	Values    []string `json:"values"`
}

var ErrArgumentMismatch = errors.New("unsupported ARC-4 signature or argument mismatch")

func Decode(sig string, args []string) (*ABIResult, error) {
	i, j := strings.Index(sig, "("), strings.LastIndex(sig, ")")
	if i < 1 || j < i || j == len(sig)-1 || len(args) == 0 || len(args) > 16 || !methodName.MatchString(sig[:i]) || !validReturn(sig[j+1:]) {
		return nil, ErrArgumentMismatch
	}
	hash := sha512.Sum512_256([]byte(sig))
	selector, e := base64.StdEncoding.DecodeString(args[0])
	if e != nil || !bytes.Equal(hash[:4], selector) {
		return nil, ErrArgumentMismatch
	}
	var types, values []string
	if j > i+1 {
		types = strings.Split(sig[i+1:j], ",")
	}
	if len(types) != len(args)-1 {
		return nil, ErrArgumentMismatch
	}
	for k, t := range types {
		b, e := base64.StdEncoding.DecodeString(args[k+1])
		if e != nil {
			return nil, ErrArgumentMismatch
		}
		switch {
		case strings.HasPrefix(t, "uint") && len(b) > 0 && len(b) <= 64 && t == "uint"+ledger.Text(len(b)*8):
			values = append(values, new(big.Int).SetBytes(b).String())
		case t == "address" && len(b) == 32:
			values = append(values, ledger.Address(b))
		case t == "bool" && len(b) == 1 && (b[0] == 0 || b[0] == 128):
			values = append(values, ledger.Text(b[0] == 128))
		case t == "string" && len(b) >= 2 && int(binary.BigEndian.Uint16(b)) == len(b)-2 && utf8.Valid(b[2:]):
			values = append(values, string(b[2:]))
		case t == "byte[]" && len(b) >= 2 && int(binary.BigEndian.Uint16(b)) == len(b)-2:
			values = append(values, fmt.Sprintf("%x", b[2:]))
		case (t == "account" || t == "asset" || t == "application" || t == "byte") && len(b) == 1:
			values = append(values, t+" "+ledger.Text(b[0]))
		default:
			return nil, ErrArgumentMismatch
		}
	}
	return &ABIResult{Signature: sig, Values: values}, nil
}

package ledger

// Transaction is a view over a provider record. The original object remains
// the wire representation, including unrecognized extensions and inner rows.
type Transaction struct {
	Fields                          Record
	Kind, Sender                    string
	Payment, Transfer, Config, Call Record
}

func ViewTransaction(fields Record) Transaction {
	kind, _ := fields["tx-type"].(string)
	sender, _ := fields["sender"].(string)
	return Transaction{
		Fields: fields, Kind: kind, Sender: sender,
		Payment:  Object(fields["payment-transaction"]),
		Transfer: Object(fields["asset-transfer-transaction"]),
		Config:   Object(fields["asset-config-transaction"]),
		Call:     Object(fields["application-transaction"]),
	}
}

// Resource IDs stay decimal strings. A missing or zero ID in a creation
// payload refers to the index assigned by the ledger, if available.
type ResourceReference struct {
	ID       string
	Creation bool
}

func (tx Transaction) Resource() ResourceReference {
	var payload Record
	var key, assigned string
	switch tx.Kind {
	case "appl":
		payload, key, assigned = tx.Call, "application-id", "created-application-index"
	case "acfg":
		payload, key, assigned = tx.Config, "asset-id", "created-asset-index"
	case "axfer":
		id, _ := tx.Transfer["asset-id"].(string)
		return ResourceReference{ID: id}
	default:
		return ResourceReference{}
	}
	current, _ := payload[key].(string)
	if n, _ := CheckedUint(current); n > 0 {
		return ResourceReference{ID: current}
	}
	id, _ := tx.Fields[assigned].(string)
	return ResourceReference{ID: id, Creation: payload != nil || id != ""}
}

// Summary deliberately copies only fields used to render activity and links.
// Never share an argument list or another mutable extension with a stream.
func (tx Transaction) Summary() Record {
	item := Record{}
	for _, key := range []string{"id", "sender", "tx-type", "operation", "created-asset-index", "created-application-index", "confirmed-round"} {
		if value, ok := tx.Fields[key]; ok {
			item[key] = value
		}
	}
	for _, ref := range []struct {
		payload    Record
		field, key string
	}{
		{tx.Call, "application-transaction", "application-id"},
		{tx.Config, "asset-config-transaction", "asset-id"},
		{tx.Transfer, "asset-transfer-transaction", "asset-id"},
	} {
		if value, ok := ref.payload[ref.key]; ok {
			item[ref.field] = Record{ref.key: value}
		}
	}
	return item
}

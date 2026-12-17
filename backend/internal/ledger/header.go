package ledger

// BlockHeader keeps extension fields intact while exposing exact values for metrics.
type BlockHeader struct {
	Fields                    Record
	Round, Timestamp, Counter uint64
	HasCounter                bool
}

func ParseHeader(fields Record) (BlockHeader, bool) {
	if !Header(fields) {
		return BlockHeader{}, false
	}
	counter, present := CheckedUint(fields["txn-counter"])
	return BlockHeader{Fields: fields, Round: Uint(fields["round"]), Timestamp: Uint(fields["timestamp"]), Counter: counter, HasCounter: present}, true
}
func (h BlockHeader) CountSince(previous BlockHeader) (uint64, bool) {
	if !h.HasCounter || !previous.HasCounter || h.Round == 0 || h.Round-1 != previous.Round || h.Counter < previous.Counter {
		return 0, false
	}
	return h.Counter - previous.Counter, true
}

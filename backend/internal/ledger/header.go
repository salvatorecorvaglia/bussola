package ledger

// BlockHeader keeps extension fields intact while exposing exact values for metrics.
type BlockHeader struct {
	Fields                    Record
	Round, Timestamp, Counter uint64
	HasCounter                bool
}

func ParseHeader(fields Record) (BlockHeader, bool) {
	round, roundOK := CheckedUint(fields["round"])
	timestamp, timeOK := CheckedUint(fields["timestamp"])
	counter, present := CheckedUint(fields["txn-counter"])
	_, hasCounter := fields["txn-counter"]
	if !roundOK || !timeOK || hasCounter && !present || !optionalAddress(fields, "proposer") || !optionalNumber(fields, "count") {
		return BlockHeader{}, false
	}
	return BlockHeader{Fields: fields, Round: round, Timestamp: timestamp, Counter: counter, HasCounter: present}, true
}
func (h BlockHeader) CountSince(previous BlockHeader) (uint64, bool) {
	if !h.HasCounter || !previous.HasCounter || h.Round == 0 || h.Round-1 != previous.Round || h.Counter < previous.Counter {
		return 0, false
	}
	return h.Counter - previous.Counter, true
}

const MaxHeaders = 41

type HeaderWindow struct{ Min, Max, Limit uint64 }

// Parse is shared by cache admission and dashboard construction. Indexer
// lag and sparse results are legal, but duplicate or reordered rows are not.
func (w HeaderWindow) Parse(record Record) ([]BlockHeader, bool) {
	value, exists := record["blocks"]
	if value == nil {
		value, exists = record["block-headers"]
	}
	if !exists || w.Min > w.Max {
		return nil, false
	}
	if value == nil {
		return nil, true
	}
	rows, ok := value.([]any)
	if !ok || uint64(len(rows)) > min(MaxHeaders, w.Limit) {
		return nil, false
	}
	result := make([]BlockHeader, len(rows))
	for i, raw := range rows {
		h, valid := ParseHeader(Object(raw))
		if !valid || h.Round < w.Min || h.Round > w.Max || i > 0 && h.Round <= result[i-1].Round {
			return nil, false
		}
		result[i] = h
	}
	return result, true
}

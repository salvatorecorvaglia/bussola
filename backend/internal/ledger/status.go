package ledger

// Status retains the original round text for API responses and a checked
// integer for arithmetic. A valid round alone is enough for the dashboard.
// Readiness additionally requires explicit synchronization and health data.
type Status struct {
	Round     uint64
	RoundText string
	Ready     bool
}

func ParseNodeStatus(record Record) (Status, bool) {
	text, _ := record["last-round"].(string)
	round, valid := CheckedUint(text)
	catchup, known := CheckedUint(record["catchup-time"])
	return Status{Round: round, RoundText: text, Ready: valid && known && catchup == 0}, valid
}

func ParseIndexerHealth(record Record) (Status, bool) {
	text, _ := record["round"].(string)
	round, valid := CheckedUint(text)
	ready := valid && record["is-migrating"] == false && record["db-available"] == true
	return Status{Round: round, RoundText: text, Ready: ready}, valid
}

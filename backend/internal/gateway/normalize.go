package gateway

import (
	"bussola/internal/ledger"
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// Keep number lexemes exact, even inside unknown provider extensions.
// Nested containers already share their backing storage with the record.
func normalize(value any) {
	switch fields := value.(type) {
	case ledger.Record:
		for key, item := range fields {
			switch v := item.(type) {
			case json.Number:
				fields[key] = v.String()
			case ledger.Record, []any:
				normalize(v)
			}
		}
	case []any:
		for i, item := range fields {
			switch v := item.(type) {
			case json.Number:
				fields[i] = v.String()
			case ledger.Record, []any:
				normalize(v)
			}
		}
	}
}

// A decoder can read successive independent JSON objects. Reuse its
// scratch buffer only after it has consumed exactly one complete response.
// Never return a decoder with unread bytes or a sticky error to the pool.
type recordDecoder struct {
	input bytes.Reader
	json  *json.Decoder
}

func newRecordDecoder() *recordDecoder {
	reader := new(recordDecoder)
	reader.json = json.NewDecoder(&reader.input)
	reader.json.UseNumber()
	return reader
}

var decoders = sync.Pool{New: func() any { return newRecordDecoder() }}

func decode(data []byte) ledger.Record {
	const maxReusable = 2 << 20
	data = bytes.TrimRight(data, " \t\n\r")
	reader := decoders.Get().(*recordDecoder)
	reader.input.Reset(data)
	start := reader.json.InputOffset()
	var out ledger.Record
	if err := reader.json.Decode(&out); err != nil || out == nil || reader.json.InputOffset()-start != int64(len(data)) {
		return nil
	}
	if len(data) <= maxReusable {
		reader.input.Reset(nil)
		decoders.Put(reader)
	}
	normalize(out)
	return out
}

func validatedRecord(kind, path string, body []byte) (ledger.Record, int) {
	record := decode(body)
	if kind == "NFD" && record != nil {
		return record, ledger.Resolution(strings.TrimPrefix(path, "/nfd/"), record, time.Now())
	}
	if record == nil || !ledger.Valid(path, record) {
		return nil, 502
	}
	return record, 200
}

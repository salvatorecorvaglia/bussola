package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"testing"
)

func TestResponseBoundaries(t *testing.T) {
	for _, body := range []string{"", "null", "[]", "{", "{}{}", "{} false", "{}\x00", "{}\v", "{}\n{", "1e999"} {
		if decode([]byte(body)) != nil {
			t.Errorf("accepted %q", body)
		}
		if got := decode([]byte(" \n{\"round\":18446744073709551615}\t\r\n")); got["round"] != "18446744073709551615" {
			t.Fatal(got)
		}
	}
	first := decode([]byte(`{"extra":[{"n":1.20e-5},"a\\b"]}`))
	for range 20 {
		decode([]byte(`{"other":99999999999999999999999999999999999}`))
	}
	if data, _ := json.Marshal(first); string(data) != `{"extra":[{"n":"1.20e-5"},"a\\b"]}` {
		t.Fatal(first)
	}
}

func FuzzDecode(f *testing.F) {
	for _, s := range []string{`{"x":[1,2,"3"]}`, "{}\n{}", " {}\t", "null", "{}!"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		d := json.NewDecoder(bytes.NewReader(body))
		d.UseNumber()
		var want map[string]any
		if d.Decode(&want) != nil || d.Decode(new(any)) != io.EOF {
			want = nil
		}
		referenceNormalize(want)
		if got := decode(body); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, want %#v", got, want)
		}
	})
}

// Independent one-shot decoder oracle, including nested array numbers.
func referenceNormalize(value any) any {
	switch v := value.(type) {
	case json.Number:
		return v.String()
	case map[string]any:
		for k, x := range v {
			v[k] = referenceNormalize(x)
		}
	case []any:
		for i, x := range v {
			v[i] = referenceNormalize(x)
		}
	}
	return value
}

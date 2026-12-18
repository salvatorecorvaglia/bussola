package ledger

import (
	"fmt"
	"strconv"
)

type Record = map[string]any

func Object(x any) Record { v, _ := x.(Record); return v }

func List(x any) []any { v, _ := x.([]any); return v }

func Text(x any) string {
	if s, ok := x.(string); ok {
		return s
	}
	return fmt.Sprint(x)
}

func CheckedUint(x any) (uint64, bool) {
	s, ok := x.(string)
	if !ok || len(s) > 20 {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

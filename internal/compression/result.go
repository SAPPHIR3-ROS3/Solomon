package compression

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	KindItems  = "json"
	KindLog    = "log"
	KindSearch = "search"
	MinBytes   = 800
)

type Result struct {
	Kind    string
	Variant string
	Text    string
	Saved   string
	Kept    int
	Total   int
	Whole   bool
}

func Compress(text string, query Query) (Result, bool) {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) < MinBytes {
		return Result{}, false
	}
	if (trimmed[0] == '[' || trimmed[0] == '{') && json.Valid([]byte(trimmed)) {
		return Items(text, query)
	}
	if result, ok := Matches(text, query); ok {
		return result, true
	}
	if !isLog(text) {
		return Result{}, false
	}
	return Logs(text, query)
}

func shorten(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	kept := clip(text, limit)
	return fmt.Sprintf("%s [... %d bytes omitted ...]", kept, len(text)-len(kept))
}

package tooling

import (
	"encoding/json"
	"strings"
)

func SSHSummary(raw json.RawMessage) string {
	var args struct {
		Host   string `json:"host"`
		Script string `json:"script"`
	}
	if json.Unmarshal(raw, &args) != nil {
		return strings.TrimSpace(string(raw))
	}
	return strings.TrimSpace(args.Host + " " + strings.Join(strings.Fields(args.Script), " "))
}

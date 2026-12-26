package tooling

import (
	"encoding/json"
	"strings"
)

func VirtualizationSummary(raw json.RawMessage) string {
	var args struct {
		Action   string   `json:"action"`
		Engine   string   `json:"engine"`
		Resource string   `json:"resource"`
		Name     string   `json:"name"`
		Image    string   `json:"image"`
		Snapshot string   `json:"snapshot"`
		Command  []string `json:"command"`
		Args     []string `json:"args"`
	}
	if json.Unmarshal(raw, &args) != nil {
		return strings.TrimSpace(string(raw))
	}
	words := append([]string{args.Engine, args.Action, args.Resource, args.Name, args.Image, args.Snapshot}, args.Args...)
	return strings.Join(strings.Fields(strings.Join(append(words, args.Command...), " ")), " ")
}

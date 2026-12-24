package tools

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type orchestrateCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Result    json.RawMessage `json:"result"`
	Branch    *int            `json:"branch,omitempty"`
	failure   string
}

func callNotices(calls []orchestrateCall) []string {
	var notices []string
	for _, call := range calls {
		if call.Name != "editFile" && call.Name != "shell" && call.Name != "copyFile" {
			continue
		}
		var result struct {
			Notice string `json:"notice"`
		}
		if json.Unmarshal(call.Result, &result) == nil && result.Notice != "" && !slices.Contains(notices, result.Notice) {
			notices = append(notices, result.Notice)
		}
	}
	return notices
}

func orchestrationCallFailure(name string, result json.RawMessage, err error) string {
	if err != nil {
		return fmt.Sprintf("%s: %v", name, err)
	}
	if name != "shell" {
		return ""
	}
	var shell struct {
		Exit   int    `json:"exit"`
		Output string `json:"output"`
		Error  string `json:"shell_error"`
	}
	if json.Unmarshal(result, &shell) != nil {
		return ""
	}
	if shell.Error != "" {
		return "shell: " + shell.Error
	}
	if shell.Exit != 0 {
		if output := strings.TrimSpace(shell.Output); output != "" {
			line, _, _ := strings.Cut(output, "\n")
			return "shell: " + line
		}
	}
	return ""
}

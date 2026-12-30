package tooling

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

const (
	webSearchDisplayDefaultMaxResults = 10
	webSearchDisplayDefaultTimeoutS   = 30
)

func WriteToolDisplayLines(out io.Writer, cpSeq int, branchKey string, lines []string) {
	writeToolDisplayLines(out, cpSeq, branchKey, lines, terminalWidthForWriter(out))
}

func FormatToolDisplayLines(name string, rawArgs json.RawMessage) []string {
	m := parseToolDisplayArgs(rawArgs)
	switch name {
	case "shell":
		return formatShellToolDisplayLines(m)
	case "readFile":
		return []string{termcolor.ToolHeaderLine("readFile", jsonDisplayString(m["path"]))}
	case "find":
		return formatFindToolDisplayLines(m)
	case "listDir":
		return []string{termcolor.ToolHeaderLine("listDir", jsonDisplayString(m["path"]))}
	case "languageServer":
		return []string{termcolor.ToolHeaderLine("languageServer", languageServerDisplay(m))}
	case "ssh":
		return []string{termcolor.ToolHeaderLine("ssh", SSHSummary(rawArgs))}
	case "virtualization":
		return []string{termcolor.ToolHeaderLine("virtualization", VirtualizationSummary(rawArgs))}
	case "tree":
		return []string{termcolor.ToolHeaderLine("tree", jsonDisplayString(m["path"]))}
	case "editFile":
		return formatEditFileToolDisplayLines(m)
	case "subagent":
		return formatSubagentToolDisplayLines(m)
	case "loadSkill":
		return []string{termcolor.ToolHeaderLine("loadSkill", jsonDisplayString(m["name"]))}
	case "installSkill":
		return []string{termcolor.ToolHeaderLine("installSkill", "skills")}
	case "searchSkill":
		return []string{termcolor.ToolHeaderLine("searchSkill", jsonDisplayString(m["query"]))}
	case "searchTools":
		return []string{termcolor.ToolHeaderLine("searchTools", jsonDisplayString(m["query"]))}
	case "orchestrate":
		return formatOrchestrateToolDisplayLines(m)
	case "switchMode":
		return formatSwitchModeToolDisplayLines(m)
	case "fetchWeb":
		return formatFetchWebToolDisplayLines(m)
	case "webSearch":
		return formatWebSearchToolDisplayLines(m)
	case "httpRequest":
		return []string{termcolor.ToolHeaderLine("httpRequest", httpRequestDisplay(m))}
	case "cloakBrowser":
		return []string{termcolor.ToolHeaderLine("cloakBrowser", cloakBrowserDisplay(m))}
	case "createPlan":
		return formatCreatePlanToolDisplayLines(m)
	case "editPlan":
		return formatEditPlanToolDisplayLines(m)
	case "buildPlan":
		return formatBuildPlanToolDisplayLines(m)
	case "addTodo":
		return formatAddTodoToolDisplayLines(m)
	case "todoList":
		return formatTodoListToolDisplayLines(m)
	case "checkTodo":
		return formatCheckTodoToolDisplayLines(m)
	case "removeTodo":
		return formatRemoveTodoToolDisplayLines(m)
	case "checkPlan":
		return formatCheckPlanToolDisplayLines(m)
	case "deletePlan":
		return formatDeletePlanToolDisplayLines(m)
	case "deepResearch":
		return formatDeepResearchToolDisplayLines(m)
	case "researchStatus":
		return formatResearchStatusToolDisplayLines(m)
	default:
		return []string{termcolor.WrapTool(fallbackToolDisplayLine(name, rawArgs))}
	}
}

func formatFindToolDisplayLines(m map[string]json.RawMessage) []string {
	mode := "text"
	if jsonDisplayBool(m["files"]) {
		mode = "files"
	}
	lines := []string{termcolor.ToolHeaderLine("find", mode)}
	appendFindToolParameter(&lines, "pattern", jsonDisplayString(m["pattern"]))
	if p := jsonDisplayString(m["path"]); p != "" && p != "." {
		appendFindToolParameter(&lines, "path", p)
	}
	appendFindToolParameter(&lines, "pathGlob", jsonDisplayString(m["pathGlob"]))
	appendFindToolParameter(&lines, "outputMode", jsonDisplayString(m["outputMode"]))
	if jsonDisplayBool(m["caseInsensitive"]) {
		appendFindToolParameter(&lines, "caseInsensitive", "true")
	}
	if n := jsonDisplayIntPtr(m["contextBefore"]); n != nil {
		appendFindToolParameter(&lines, "contextBefore", strconv.Itoa(*n))
	}
	if n := jsonDisplayIntPtr(m["contextAfter"]); n != nil {
		appendFindToolParameter(&lines, "contextAfter", strconv.Itoa(*n))
	}
	if n := jsonDisplayIntPtr(m["context"]); n != nil {
		appendFindToolParameter(&lines, "context", strconv.Itoa(*n))
	}
	if n := jsonDisplayIntPtr(m["headLimit"]); n != nil {
		appendFindToolParameter(&lines, "headLimit", strconv.Itoa(*n))
	}
	if jsonDisplayBool(m["multiline"]) {
		appendFindToolParameter(&lines, "multiline", "true")
	}
	if n := jsonDisplayIntPtr(m["timeoutSeconds"]); n != nil {
		appendFindToolParameter(&lines, "timeoutSeconds", strconv.Itoa(*n))
	}
	return lines
}

func appendFindToolParameter(lines *[]string, label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	*lines = append(*lines, termcolor.WrapTool("      "+label+": "+value))
}

func jsonDisplayBool(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return b
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func formatShellToolDisplayLines(m map[string]json.RawMessage) []string {
	body := jsonDisplayString(m["command"])
	if t := jsonDisplayIntPtr(m["timeoutSeconds"]); t != nil {
		body += fmt.Sprintf(" • %ds", *t)
	}
	return []string{termcolor.ToolHeaderLine("shell", body)}
}

func splitEditContentLines(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, "\n")
	if n := len(parts); n > 0 && parts[n-1] == "" {
		parts = parts[:n-1]
	}
	return parts
}

func editDisplayLine(ln string) string {
	if ln == "" {
		return " "
	}
	return ln
}

func subagentHeaderSuffix(m map[string]json.RawMessage) string {
	mode := ""
	if !jsonDisplayBool(m["run_in_background"]) {
		mode = "sync"
	}
	if re := jsonDisplayString(m["reasoningEffort"]); re != "" && re != "none" {
		if mode == "" {
			return re
		}
		return mode + ", " + re
	}
	return mode
}

func formatSubagentToolDisplayLines(m map[string]json.RawMessage) []string {
	sysPath := jsonDisplayString(m["sysPromptPath"])
	task := jsonDisplayString(m["task"])
	label := subagentSysPromptDisplay(sysPath)
	suffix := subagentHeaderSuffix(m)
	if label != "" && suffix != "" {
		label = label + " (" + suffix + ")"
	} else if label == "" {
		label = suffix
	}
	lines := []string{termcolor.ToolHeaderLine("subagent", label)}
	if task != "" {
		lines = append(lines, termcolor.WrapTool(task))
	}
	if v := jsonDisplayString(m["resume"]); v != "" {
		lines = append(lines, termcolor.ToolHeaderLine("subagent", "resume="+v))
	}
	return lines
}

func subagentSysPromptDisplay(sysPromptPath string) string {
	p := strings.TrimSpace(sysPromptPath)
	if p == "" {
		return ""
	}
	tplDir, err := paths.PromptTemplatesDir()
	if err != nil {
		return p
	}
	absTplDir, err := filepath.Abs(tplDir)
	if err != nil {
		return p
	}
	candidates := []string{p}
	if !filepath.IsAbs(p) {
		candidates = append(candidates, filepath.Join(tplDir, p))
	}
	for _, c := range candidates {
		abs, err := filepath.Abs(filepath.Clean(c))
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(absTplDir, abs)
		if err != nil || !pathWithinDir(absTplDir, abs) {
			continue
		}
		if !strings.EqualFold(filepath.Ext(abs), ".tmpl") {
			continue
		}
		return strings.TrimSuffix(filepath.Base(rel), ".tmpl")
	}
	return p
}

func pathWithinDir(dir, target string) bool {
	dir = filepath.Clean(dir)
	target = filepath.Clean(target)
	if dir == target {
		return true
	}
	sep := string(filepath.Separator)
	prefix := dir + sep
	if len(target) <= len(prefix) {
		return false
	}
	return strings.EqualFold(target[:len(prefix)], prefix)
}

func formatFetchWebToolDisplayLines(m map[string]json.RawMessage) []string {
	body := jsonDisplayString(m["url"])
	if t := jsonDisplayIntPtr(m["timeoutSeconds"]); t != nil {
		body += fmt.Sprintf(" [• %d]", *t)
	}
	return []string{termcolor.ToolHeaderLine("fetchWeb", body)}
}

func httpRequestDisplay(m map[string]json.RawMessage) string {
	method := strings.ToUpper(strings.TrimSpace(jsonDisplayString(m["method"])))
	if method == "" {
		method = "GET"
	}
	return strings.TrimSpace(method + " " + jsonDisplayString(m["url"]))
}

func languageServerDisplay(m map[string]json.RawMessage) string {
	parts := []string{jsonDisplayString(m["action"])}
	for _, key := range []string{"path", "language", "symbol", "query", "title"} {
		if value := jsonDisplayString(m[key]); value != "" {
			parts = append(parts, value)
		}
	}
	if name := jsonDisplayString(m["newName"]); name != "" {
		parts = append(parts, "→ "+name)
	}
	return strings.Join(parts, " ")
}

func cloakBrowserDisplay(m map[string]json.RawMessage) string {
	parts := []string{jsonDisplayString(m["tool"])}
	inner := parseToolDisplayArgs(m["args"])
	for _, key := range []string{"url", "host", "address"} {
		if v := jsonDisplayString(inner[key]); v != "" {
			parts = append(parts, v)
			break
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func formatWebSearchToolDisplayLines(m map[string]json.RawMessage) []string {
	query := jsonDisplayString(m["query"])
	engine := jsonDisplayString(m["engine"])
	maxResults := webSearchDisplayDefaultMaxResults
	if n := jsonDisplayIntPtr(m["maxResults"]); n != nil {
		maxResults = *n
	}
	timeout := webSearchDisplayDefaultTimeoutS
	if t := jsonDisplayIntPtr(m["timeoutSeconds"]); t != nil {
		timeout = *t
	}
	meta := formatWebSearchMeta(engine, maxResults, timeout)
	lines := []string{termcolor.ToolLine("webSearch", meta) + termcolor.WrapThinking(query)}
	if ex := formatToolDisplayExtrasLine(m["extras"]); ex != "" {
		lines = append(lines, termcolor.ToolLine("webSearch", ex))
	}
	return lines
}

func formatWebSearchMeta(engine string, maxResults, timeout int) string {
	var parens string
	customMax := maxResults != webSearchDisplayDefaultMaxResults
	customTimeout := timeout != webSearchDisplayDefaultTimeoutS
	switch {
	case customMax && customTimeout:
		parens = fmt.Sprintf("(%d result • %ds)", maxResults, timeout)
	case customMax:
		parens = fmt.Sprintf("(%d result)", maxResults)
	case customTimeout:
		parens = fmt.Sprintf("(%ds)", timeout)
	}
	enginePart := ""
	if engine != "" {
		enginePart = engine + " "
	}
	if parens != "" {
		return fmt.Sprintf("• %s%s | ", enginePart, parens)
	}
	if enginePart != "" {
		return "• " + strings.TrimSpace(enginePart) + " | "
	}
	return "• | "
}

func formatToolDisplayExtrasLine(raw json.RawMessage) string {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || len(obj) == 0 {
		return ""
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return strings.TrimSpace(string(raw))
	}
	return buf.String()
}

func fallbackToolDisplayLine(name string, rawArgs json.RawMessage) string {
	s := string(rawArgs)
	if len(rawArgs) > 0 && json.Valid(rawArgs) {
		var buf bytes.Buffer
		if err := json.Compact(&buf, rawArgs); err == nil {
			s = buf.String()
		}
	}
	return fmt.Sprintf("Tool: %s(%s)", name, s)
}

func parseToolDisplayArgs(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err == nil && len(m) > 0 {
		return m
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && json.Unmarshal([]byte(s), &m) == nil && len(m) > 0 {
		return m
	}
	return map[string]json.RawMessage{}
}

func jsonDisplayString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.TrimSpace(string(raw))
}

func jsonDisplayIntPtr(raw json.RawMessage) *int {
	if len(raw) == 0 {
		return nil
	}
	var n int
	if json.Unmarshal(raw, &n) == nil {
		return &n
	}
	return nil
}

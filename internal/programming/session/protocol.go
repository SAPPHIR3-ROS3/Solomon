package session

import (
	"encoding/json"
	"fmt"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

type location struct {
	URI                  string `json:"uri"`
	Range                Range  `json:"range"`
	TargetURI            string `json:"targetUri"`
	TargetSelectionRange *Range `json:"targetSelectionRange"`
}

func (l location) target() (string, Range) {
	if l.TargetURI != "" && l.TargetSelectionRange != nil {
		return l.TargetURI, *l.TargetSelectionRange
	}
	return l.URI, l.Range
}

type diagnostic struct {
	Range    Range           `json:"range"`
	Severity int             `json:"severity"`
	Code     json.RawMessage `json:"code"`
	Source   string          `json:"source"`
	Message  string          `json:"message"`
}

type symbol struct {
	Name           string   `json:"name"`
	Detail         string   `json:"detail"`
	Kind           int      `json:"kind"`
	ContainerName  string   `json:"containerName"`
	Range          *Range   `json:"range"`
	SelectionRange *Range   `json:"selectionRange"`
	Location       location `json:"location"`
	Children       []symbol `json:"children"`
}

type hierarchyItem struct {
	Name           string `json:"name"`
	Detail         string `json:"detail"`
	Kind           int    `json:"kind"`
	URI            string `json:"uri"`
	SelectionRange Range  `json:"selectionRange"`
}

type command struct {
	Title     string          `json:"title"`
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type codeAction struct {
	Title       string          `json:"title"`
	Kind        string          `json:"kind"`
	IsPreferred bool            `json:"isPreferred"`
	Edit        json.RawMessage `json:"edit"`
	Command     json.RawMessage `json:"command"`
	Arguments   json.RawMessage `json:"arguments"`
	Disabled    *struct {
		Reason string `json:"reason"`
	} `json:"disabled"`
	raw json.RawMessage
}

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *ResponseError   `json:"error,omitempty"`
}

const (
	codeMethodNotFound  = -32601
	codeContentModified = -32801
	codeServerCancelled = -32802
)

type ResponseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("language server error %d: %s", e.Code, e.Message)
}

var symbolKinds = []string{"", "file", "module", "namespace", "package", "class", "method", "property", "field", "constructor", "enum", "interface", "function", "variable", "constant", "string", "number", "boolean", "array", "object", "key", "null", "enum member", "struct", "event", "operator", "type parameter"}

var completionKinds = []string{"", "text", "method", "function", "constructor", "field", "variable", "class", "interface", "module", "property", "unit", "value", "enum", "keyword", "snippet", "color", "file", "reference", "folder", "enum member", "constant", "struct", "event", "operator", "type parameter"}

var severities = []string{"", "error", "warning", "information", "hint"}

func label(names []string, value int) string {
	if value < 0 || value >= len(names) {
		return ""
	}
	return names[value]
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func clientCapabilities() map[string]any {
	kinds := func(count int) map[string]any {
		values := make([]int, count)
		for i := range values {
			values[i] = i + 1
		}
		return map[string]any{"valueSet": values}
	}
	link := map[string]any{"linkSupport": true}
	return map[string]any{
		"general": map[string]any{"positionEncodings": []string{"utf-16"}},
		"window":  map[string]any{"workDoneProgress": true},
		"workspace": map[string]any{
			"applyEdit": true, "configuration": true, "workspaceFolders": true,
			"workspaceEdit": map[string]any{
				"documentChanges": true, "failureHandling": "abort",
				"resourceOperations": []string{"create", "rename", "delete"},
			},
			"didChangeWatchedFiles": map[string]any{"dynamicRegistration": true, "relativePatternSupport": true},
			"symbol":                map[string]any{"symbolKind": kinds(26)},
			"executeCommand":        map[string]any{},
			"diagnostics":           map[string]any{"refreshSupport": true},
		},
		"textDocument": map[string]any{
			"synchronization": map[string]any{"didSave": true},
			"definition":      link, "declaration": link, "typeDefinition": link, "implementation": link,
			"references":         map[string]any{},
			"hover":              map[string]any{"contentFormat": []string{"plaintext", "markdown"}},
			"signatureHelp":      map[string]any{"signatureInformation": map[string]any{"documentationFormat": []string{"plaintext", "markdown"}, "activeParameterSupport": true}},
			"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true, "symbolKind": kinds(26)},
			"completion":         map[string]any{"completionItem": map[string]any{"snippetSupport": false, "documentationFormat": []string{"plaintext", "markdown"}}, "completionItemKind": kinds(25)},
			"rename":             map[string]any{"prepareSupport": true},
			"formatting":         map[string]any{},
			"rangeFormatting":    map[string]any{},
			"callHierarchy":      map[string]any{},
			"typeHierarchy":      map[string]any{},
			"publishDiagnostics": map[string]any{"versionSupport": true, "relatedInformation": true, "dataSupport": true, "codeDescriptionSupport": true},
			"diagnostic":         map[string]any{"relatedDocumentSupport": false},
			"codeAction": map[string]any{
				"isPreferredSupport": true, "disabledSupport": true, "dataSupport": true,
				"resolveSupport":           map[string]any{"properties": []string{"edit", "command"}},
				"codeActionLiteralSupport": map[string]any{"codeActionKind": map[string]any{"valueSet": []string{"", "quickfix", "refactor", "refactor.extract", "refactor.inline", "refactor.rewrite", "source", "source.organizeImports", "source.fixAll"}}},
			},
		},
		"experimental": map[string]any{"serverStatusNotification": true},
	}
}

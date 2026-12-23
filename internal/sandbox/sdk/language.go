package sdk

import (
	"encoding/json"
	"fmt"
	"strings"
)

type LanguageRequest struct {
	Action         string `json:"action"`
	Path           string `json:"path,omitempty"`
	Language       string `json:"language,omitempty"`
	Line           int    `json:"line,omitempty"`
	Column         int    `json:"column,omitempty"`
	EndLine        int    `json:"endLine,omitempty"`
	EndColumn      int    `json:"endColumn,omitempty"`
	Symbol         string `json:"symbol,omitempty"`
	Query          string `json:"query,omitempty"`
	NewName        string `json:"newName,omitempty"`
	Kind           string `json:"kind,omitempty"`
	Title          string `json:"title,omitempty"`
	Apply          bool   `json:"apply,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
}

type LanguageItem struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"endLine"`
	EndColumn int    `json:"endColumn"`
	Text      string `json:"text"`
	NewText   string `json:"newText"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Container string `json:"container"`
	Detail    string `json:"detail"`
	Severity  string `json:"severity"`
	Source    string `json:"source"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	Preferred bool   `json:"preferred"`
	Lines     []int  `json:"lines"`
}

type LanguageResult struct {
	Action      string         `json:"action"`
	Server      string         `json:"server"`
	Items       []LanguageItem `json:"items"`
	Count       int            `json:"count"`
	Truncated   bool           `json:"truncated"`
	Incomplete  bool           `json:"incomplete"`
	Approximate bool           `json:"approximate"`
	Applied     bool           `json:"applied"`
	Files       []string       `json:"files"`
	Note        string         `json:"note"`
}

func LanguageServer(request LanguageRequest, intent string) (LanguageResult, error) {
	data, err := json.Marshal(request)
	if err != nil {
		return LanguageResult{}, err
	}
	var args map[string]any
	if err := json.Unmarshal(data, &args); err != nil {
		return LanguageResult{}, err
	}
	args["intent"] = intent
	raw, err := callTool("languageServer", args)
	if err != nil {
		return LanguageResult{}, err
	}
	var result LanguageResult
	err = json.Unmarshal(raw, &result)
	return result, err
}

func languageItems(request LanguageRequest, intent string) ([]LanguageItem, error) {
	result, err := LanguageServer(request, intent)
	if err != nil {
		return nil, err
	}
	if result.Incomplete || result.Truncated {
		return result.Items, fmt.Errorf("languageServer %s: partial results (%d of %d): %s", request.Action, len(result.Items), result.Count, result.Note)
	}
	return result.Items, nil
}

func Definition(path string, line int, symbol, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "definition", Path: path, Line: line, Symbol: symbol}, intent)
}

func References(path string, line int, symbol, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "references", Path: path, Line: line, Symbol: symbol}, intent)
}

func Implementations(path string, line int, symbol, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "implementation", Path: path, Line: line, Symbol: symbol}, intent)
}

func Callers(path string, line int, symbol, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "incomingCalls", Path: path, Line: line, Symbol: symbol}, intent)
}

func Hover(path string, line int, symbol, intent string) (string, error) {
	items, err := languageItems(LanguageRequest{Action: "hover", Path: path, Line: line, Symbol: symbol}, intent)
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if item.Source == "text search" {
			item.Detail = fmt.Sprintf("%s:%d (text search)\n%s", item.Path, item.Line, item.Detail)
		}
		parts = append(parts, item.Detail)
	}
	return strings.Join(parts, "\n"), err
}

func Symbols(path, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "symbols", Path: path}, intent)
}

func WorkspaceSymbols(path, query, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "workspaceSymbols", Path: path, Query: query}, intent)
}

func Diagnostics(path, intent string) ([]LanguageItem, error) {
	return languageItems(LanguageRequest{Action: "diagnostics", Path: path}, intent)
}

func RenameSymbol(path string, line int, symbol, newName, intent string) (LanguageResult, error) {
	return LanguageServer(LanguageRequest{Action: "rename", Path: path, Line: line, Symbol: symbol, NewName: newName, Apply: true}, intent)
}

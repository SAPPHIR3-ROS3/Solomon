package session

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

type Item struct {
	Path      string `json:"path,omitempty"`
	Line      int    `json:"line,omitempty"`
	Column    int    `json:"column,omitempty"`
	EndLine   int    `json:"endLine,omitempty"`
	EndColumn int    `json:"endColumn,omitempty"`
	Text      string `json:"text,omitempty"`
	NewText   string `json:"newText,omitempty"`
	Name      string `json:"name,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Container string `json:"container,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Severity  string `json:"severity,omitempty"`
	Source    string `json:"source,omitempty"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
	Preferred bool   `json:"preferred,omitempty"`
	Lines     []int  `json:"lines,omitempty"`
}

type texts struct {
	session *Session
	cache   map[string]string
}

func (s *Session) texts() *texts { return &texts{s, map[string]string{}} }

func (t *texts) get(path string) string {
	text, ok := t.cache[path]
	if !ok {
		if text, ok = t.session.unsavedText(path); ok {
			t.cache[path] = text
			return text
		}
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() <= maxDocumentSize {
			data, _ := os.ReadFile(path)
			text = string(data)
		}
		t.cache[path] = text
	}
	return text
}

func (t *texts) item(uri string, area Range) Item {
	path, ok := programming.DocumentPath(uri)
	if !ok {
		return Item{Path: uri, Line: area.Start.Line + 1, Column: area.Start.Character + 1, EndLine: area.End.Line + 1, EndColumn: area.End.Character + 1}
	}
	text, encoding := t.get(path), t.session.encoding
	return Item{
		Path: path, Line: area.Start.Line + 1, Column: column(text, area.Start, encoding),
		EndLine: area.End.Line + 1, EndColumn: column(text, area.End, encoding), Text: lineText(text, area.Start.Line),
	}
}

var locationCapabilities = map[string]string{
	"definition": "definitionProvider", "declaration": "declarationProvider", "typeDefinition": "typeDefinitionProvider",
	"implementation": "implementationProvider", "references": "referencesProvider",
}

func (s *Session) require(action, capability string) error {
	if !s.supports(capability) {
		return fmt.Errorf("%s does not support %s", s.Name(), action)
	}
	return nil
}

func (d Document) resolve(ctx context.Context, target Target) (Position, error) {
	encoding := d.session.encoding
	if target.Line > 0 && (target.Column > 0 || target.Symbol == "") {
		column := target.Column
		if column <= 0 {
			start, end, _ := lineBounds(d.Text, target.Line-1)
			column = len([]rune(d.Text[start:end])) - len([]rune(strings.TrimLeft(d.Text[start:end], " \t"))) + 1
		}
		return d.at(target.Line, column)
	}
	if target.Symbol == "" {
		return Position{}, fmt.Errorf("a line or a symbol is required")
	}
	if target.Line > 0 {
		start, end, ok := lineBounds(d.Text, target.Line-1)
		if !ok {
			return Position{}, fmt.Errorf("line %d is outside %s", target.Line, d.Path)
		}
		index := findWord(d.Text[start:end], target.Symbol)
		if index < 0 {
			return Position{}, fmt.Errorf("symbol %q is not on line %d: %s", target.Symbol, target.Line, lineText(d.Text, target.Line-1))
		}
		return position(d.Text, start+index, encoding), nil
	}
	if d.session.supports("documentSymbolProvider") {
		if symbols, err := d.symbols(ctx); err == nil {
			if found := declared(symbols, target.Symbol); found != nil {
				area := found.area()
				start, end := offset(d.Text, area.Start, encoding), offset(d.Text, area.End, encoding)
				if index := findWord(d.Text[start:max(start, end)], target.Symbol); index >= 0 {
					start += index
				}
				return position(d.Text, start, encoding), nil
			}
		}
	}
	index := findWord(d.Text, target.Symbol)
	if index < 0 {
		return Position{}, fmt.Errorf("symbol %q was not found in %s", target.Symbol, d.Path)
	}
	return position(d.Text, index, encoding), nil
}

func (s symbol) area() Range {
	if s.SelectionRange != nil {
		return *s.SelectionRange
	}
	if s.Range != nil {
		return *s.Range
	}
	return s.Location.Range
}

func declared(symbols []symbol, name string) *symbol {
	for i := range symbols {
		if plain, _, _ := strings.Cut(symbols[i].Name, "("); symbols[i].Name == name || plain == name || strings.HasSuffix(symbols[i].Name, "."+name) {
			return &symbols[i]
		}
	}
	for i := range symbols {
		if found := declared(symbols[i].Children, name); found != nil {
			return found
		}
	}
	return nil
}

func (d Document) params(at Position) map[string]any {
	return map[string]any{"textDocument": identifier(d.Path), "position": at}
}

func (d Document) Locations(ctx context.Context, action string, target Target) ([]Item, error) {
	if err := d.session.require(action, locationCapabilities[action]); err != nil {
		return nil, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	params := d.params(at)
	if action == "references" {
		params["context"] = map[string]any{"includeDeclaration": true}
	}
	var raw json.RawMessage
	if err := d.session.request(ctx, "textDocument/"+action, params, &raw); err != nil {
		return nil, err
	}
	var found []location
	if !isNull(raw) {
		if raw[0] == '{' {
			found = make([]location, 1)
			err = json.Unmarshal(raw, &found[0])
		} else {
			err = json.Unmarshal(raw, &found)
		}
		if err != nil {
			return nil, fmt.Errorf("invalid %s response: %w", action, err)
		}
	}
	items, files := []Item{}, d.session.texts()
	for _, entry := range found {
		items = append(items, files.item(entry.target()))
	}
	return items, nil
}

func (d Document) symbols(ctx context.Context) ([]symbol, error) {
	var symbols []symbol
	err := d.session.request(ctx, "textDocument/documentSymbol", map[string]any{"textDocument": identifier(d.Path)}, &symbols)
	return symbols, err
}

func (d Document) Symbols(ctx context.Context) ([]Item, error) {
	if err := d.session.require("symbols", "documentSymbolProvider"); err != nil {
		return nil, err
	}
	symbols, err := d.symbols(ctx)
	if err != nil {
		return nil, err
	}
	items, files, uri := []Item{}, d.session.texts(), programming.DocumentURI(d.Path)
	var add func([]symbol, string)
	add = func(symbols []symbol, container string) {
		for _, entry := range symbols {
			item := files.item(uri, entry.area())
			if entry.Range != nil {
				item.EndLine, item.EndColumn = entry.Range.End.Line+1, column(d.Text, entry.Range.End, d.session.encoding)
			}
			item.Name, item.Kind, item.Detail, item.Container = entry.Name, label(symbolKinds, entry.Kind), entry.Detail, container
			if item.Container == "" {
				item.Container = entry.ContainerName
			}
			items = append(items, item)
			path := entry.Name
			if container != "" {
				path = container + "." + path
			}
			add(entry.Children, path)
		}
	}
	add(symbols, "")
	return items, nil
}

func (s *Session) WorkspaceSymbols(ctx context.Context, query string) ([]Item, error) {
	if err := s.require("workspaceSymbols", "workspaceSymbolProvider"); err != nil {
		return nil, err
	}
	var symbols []symbol
	if err := s.request(ctx, "workspace/symbol", map[string]any{"query": query}, &symbols); err != nil {
		return nil, err
	}
	items, files := []Item{}, s.texts()
	for _, entry := range symbols {
		item := files.item(entry.Location.URI, entry.Location.Range)
		item.Name, item.Kind, item.Container = entry.Name, label(symbolKinds, entry.Kind), entry.ContainerName
		items = append(items, item)
	}
	return items, nil
}

func (d Document) Hierarchy(ctx context.Context, action string, target Target) ([]Item, error) {
	prepare, capability := "textDocument/prepareCallHierarchy", "callHierarchyProvider"
	method := map[string]string{
		"incomingCalls": "callHierarchy/incomingCalls", "outgoingCalls": "callHierarchy/outgoingCalls",
		"supertypes": "typeHierarchy/supertypes", "subtypes": "typeHierarchy/subtypes",
	}[action]
	if strings.HasPrefix(method, "typeHierarchy") {
		prepare, capability = "textDocument/prepareTypeHierarchy", "typeHierarchyProvider"
	}
	if err := d.session.require(action, capability); err != nil {
		return nil, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	var roots []json.RawMessage
	if err := d.session.request(ctx, prepare, d.params(at), &roots); err != nil {
		return nil, err
	}
	items, files := []Item{}, d.session.texts()
	add := func(entry hierarchyItem, calls []Range) {
		item := files.item(entry.URI, entry.SelectionRange)
		item.Name, item.Kind, item.Detail = entry.Name, label(symbolKinds, entry.Kind), entry.Detail
		for _, call := range calls {
			item.Lines = append(item.Lines, call.Start.Line+1)
		}
		items = append(items, item)
	}
	for _, root := range roots {
		var entries []json.RawMessage
		if err := d.session.request(ctx, method, map[string]any{"item": root}, &entries); err != nil {
			return nil, err
		}
		for _, raw := range entries {
			if capability == "typeHierarchyProvider" {
				var entry hierarchyItem
				if err := json.Unmarshal(raw, &entry); err != nil {
					return nil, err
				}
				add(entry, nil)
				continue
			}
			var call struct {
				From, To   hierarchyItem
				FromRanges []Range `json:"fromRanges"`
			}
			if err := json.Unmarshal(raw, &call); err != nil {
				return nil, err
			}
			if action == "incomingCalls" {
				add(call.From, call.FromRanges)
			} else {
				add(call.To, call.FromRanges)
			}
		}
	}
	return items, nil
}

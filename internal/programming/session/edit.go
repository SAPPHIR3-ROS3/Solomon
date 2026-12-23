package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

type Operation struct {
	Kind        string
	Path        string
	Destination string
	Before      string
	After       string
}

type textEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

type documentChange struct {
	Kind         string     `json:"kind"`
	URI          string     `json:"uri"`
	OldURI       string     `json:"oldUri"`
	NewURI       string     `json:"newUri"`
	Edits        []textEdit `json:"edits"`
	TextDocument struct {
		URI string `json:"uri"`
	} `json:"textDocument"`
	Options struct {
		Overwrite         bool `json:"overwrite"`
		IgnoreIfExists    bool `json:"ignoreIfExists"`
		IgnoreIfNotExists bool `json:"ignoreIfNotExists"`
	} `json:"options"`
}

type Plan struct {
	Operations []Operation
	Items      []Item
}

func (p Plan) Paths() []string {
	var paths []string
	for _, operation := range p.Operations {
		for _, path := range []string{operation.Path, operation.Destination} {
			if path != "" && !slices.Contains(paths, path) {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

type planner struct {
	session  *Session
	plan     Plan
	contents map[string]*string
}

func (s *Session) planner() *planner {
	return &planner{session: s, contents: map[string]*string{}}
}

func (p *planner) content(path string) (*string, error) {
	if text, ok := p.contents[path]; ok {
		return text, nil
	}
	if _, unsaved := p.session.unsavedText(path); unsaved {
		return nil, fmt.Errorf("%s has unsaved changes in the editor; save them before refactoring", path)
	}
	text, _, err := read(path)
	if errors.Is(err, fs.ErrNotExist) {
		p.contents[path] = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.contents[path] = &text
	return &text, nil
}

func (p *planner) edit(uri string, edits []textEdit) error {
	path, ok := programming.DocumentPath(uri)
	if !ok {
		return fmt.Errorf("the edit targets %s, which is not a file", uri)
	}
	if len(edits) == 0 {
		return nil
	}
	text, err := p.content(path)
	if err != nil {
		return err
	}
	if text == nil {
		return fmt.Errorf("the edit targets a missing file: %s", path)
	}
	after, items, err := apply(*text, path, edits, p.session.encoding)
	if err != nil {
		return err
	}
	if after == *text {
		return nil
	}
	p.plan.Items = append(p.plan.Items, items...)
	p.plan.Operations = append(p.plan.Operations, Operation{Kind: "edit", Path: path, Before: *text, After: after})
	p.contents[path] = &after
	return nil
}

func apply(text, path string, edits []textEdit, encoding string) (string, []Item, error) {
	type span struct {
		start, end int
		edit       textEdit
	}
	spans := make([]span, len(edits))
	for i, edit := range edits {
		spans[i] = span{offset(text, edit.Range.Start, encoding), offset(text, edit.Range.End, encoding), edit}
		if spans[i].end < spans[i].start {
			return "", nil, fmt.Errorf("invalid edit range in %s", path)
		}
	}
	if strings.Count(text, "\r\n")*2 > strings.Count(text, "\n") {
		for i := range spans {
			unified := strings.ReplaceAll(spans[i].edit.NewText, "\r\n", "\n")
			spans[i].edit.NewText = strings.ReplaceAll(unified, "\n", "\r\n")
		}
	}
	slices.SortStableFunc(spans, func(a, b span) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})
	var result strings.Builder
	var items []Item
	cursor := 0
	for _, entry := range spans {
		if entry.start < cursor {
			return "", nil, fmt.Errorf("overlapping edits in %s", path)
		}
		result.WriteString(text[cursor:entry.start])
		result.WriteString(entry.edit.NewText)
		cursor = entry.end
		if text[entry.start:entry.end] == entry.edit.NewText {
			continue
		}
		area := entry.edit.Range
		items = append(items, Item{
			Path: path, Line: area.Start.Line + 1, Column: column(text, area.Start, encoding),
			EndLine: area.End.Line + 1, EndColumn: column(text, area.End, encoding),
			Text: text[entry.start:entry.end], NewText: entry.edit.NewText, Kind: "edit",
		})
	}
	result.WriteString(text[cursor:])
	return result.String(), items, nil
}

func (p *planner) resource(change documentChange) error {
	uri := change.URI
	if change.Kind == "rename" {
		uri = change.OldURI
	}
	path, ok := programming.DocumentPath(uri)
	if !ok {
		return fmt.Errorf("the edit targets %s, which is not a file", uri)
	}
	operation := Operation{Kind: change.Kind, Path: path}
	switch change.Kind {
	case "create":
		existing, err := p.content(path)
		if err != nil {
			return err
		}
		if existing != nil {
			if change.Options.IgnoreIfExists && !change.Options.Overwrite {
				return nil
			}
			return fmt.Errorf("the edit would overwrite %s", path)
		}
		p.contents[path] = new(string)
	case "delete":
		existing, err := p.content(path)
		if err != nil {
			return err
		}
		if existing == nil {
			if change.Options.IgnoreIfNotExists {
				return nil
			}
			return fmt.Errorf("the edit deletes a missing file: %s", path)
		}
		operation.Before = *existing
		p.contents[path] = nil
	case "rename":
		destination, ok := programming.DocumentPath(change.NewURI)
		if !ok {
			return fmt.Errorf("the edit targets %s, which is not a file", change.NewURI)
		}
		source, err := p.content(path)
		if err != nil {
			return err
		}
		if source == nil {
			return fmt.Errorf("the edit renames a missing file: %s", path)
		}
		target, err := p.content(destination)
		if err != nil {
			return err
		}
		if target != nil {
			if change.Options.IgnoreIfExists && !change.Options.Overwrite {
				return nil
			}
			return fmt.Errorf("the edit would overwrite %s", destination)
		}
		operation.Destination = destination
		operation.Before = *source
		p.contents[path], p.contents[destination] = nil, source
	default:
		return fmt.Errorf("unsupported workspace edit %q", change.Kind)
	}
	p.plan.Operations = append(p.plan.Operations, operation)
	p.plan.Items = append(p.plan.Items, Item{Kind: operation.Kind, Path: path, NewText: operation.Destination})
	return nil
}

func (p *planner) workspace(raw json.RawMessage) error {
	if isNull(raw) {
		return nil
	}
	var edit struct {
		Changes         map[string][]textEdit `json:"changes"`
		DocumentChanges []documentChange      `json:"documentChanges"`
	}
	if err := json.Unmarshal(raw, &edit); err != nil {
		return fmt.Errorf("invalid workspace edit: %w", err)
	}
	if len(edit.DocumentChanges) > 0 {
		for _, change := range edit.DocumentChanges {
			var err error
			if change.Kind == "" {
				err = p.edit(change.TextDocument.URI, change.Edits)
			} else {
				err = p.resource(change)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	uris := make([]string, 0, len(edit.Changes))
	for uri := range edit.Changes {
		uris = append(uris, uri)
	}
	slices.Sort(uris)
	for _, uri := range uris {
		if err := p.edit(uri, edit.Changes[uri]); err != nil {
			return err
		}
	}
	return nil
}

func (o Operation) Check() error {
	if o.Kind == "create" {
		if _, err := os.Lstat(o.Path); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s already exists", o.Path)
		}
		return nil
	}
	data, err := os.ReadFile(o.Path)
	if err != nil {
		return err
	}
	if string(data) != o.Before {
		return fmt.Errorf("%s changed while the edit was computed; retry", o.Path)
	}
	if o.Kind == "rename" {
		if _, err := os.Lstat(o.Destination); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%s already exists", o.Destination)
		}
	}
	return nil
}

package session

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

func (d Document) Rename(ctx context.Context, target Target, name string) (Plan, error) {
	s := d.session
	if err := s.require("rename", "renameProvider"); err != nil {
		return Plan{}, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return Plan{}, err
	}
	if s.option("renameProvider", "prepareProvider") {
		var prepared json.RawMessage
		if err := s.request(ctx, "textDocument/prepareRename", d.params(at), &prepared); err != nil {
			return Plan{}, err
		}
		if isNull(prepared) {
			return Plan{}, fmt.Errorf("the symbol at line %d cannot be renamed", at.Line+1)
		}
	}
	params := d.params(at)
	params["newName"] = name
	var edit json.RawMessage
	if err := s.request(ctx, "textDocument/rename", params, &edit); err != nil {
		return Plan{}, err
	}
	planner := s.planner()
	err = planner.workspace(edit)
	return planner.plan, err
}

func (d Document) Format(ctx context.Context, target Target) (Plan, error) {
	s := d.session
	params := map[string]any{"textDocument": identifier(d.Path), "options": indentation(d.Text)}
	method, capability := "textDocument/formatting", "documentFormattingProvider"
	if target.Line > 0 {
		method, capability = "textDocument/rangeFormatting", "documentRangeFormattingProvider"
		area, err := d.span(target)
		if err != nil {
			return Plan{}, err
		}
		params["range"] = area
	}
	if err := s.require("format", capability); err != nil {
		return Plan{}, err
	}
	var edits []textEdit
	if err := s.request(ctx, method, params, &edits); err != nil {
		return Plan{}, err
	}
	planner := s.planner()
	err := planner.edit(programming.DocumentURI(d.Path), edits)
	return planner.plan, err
}

func indentation(text string) map[string]any {
	size, spaces := 0, true
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(line, "\t") {
			spaces = false
			size = 4
			break
		}
		width := len(line) - len(strings.TrimLeft(line, " "))
		if width > 1 && (size == 0 || width < size) {
			size = width
		}
	}
	if size == 0 || size > 8 {
		size = 4
	}
	return map[string]any{"tabSize": size, "insertSpaces": spaces, "trimTrailingWhitespace": true, "insertFinalNewline": true}
}

func overlaps(a, b Range) bool {
	before := func(x, y Position) bool {
		return x.Line < y.Line || x.Line == y.Line && x.Character < y.Character
	}
	return !before(a.End, b.Start) && !before(b.End, a.Start)
}

func (d Document) actions(ctx context.Context, target Target, kind string) ([]codeAction, error) {
	s := d.session
	if err := s.require("codeActions", "codeActionProvider"); err != nil {
		return nil, err
	}
	if target.Symbol != "" && target.Column <= 0 {
		at, err := d.resolve(ctx, target)
		if err != nil {
			return nil, err
		}
		target.Line = at.Line + 1
		target.Column = column(d.Text, at, s.encoding)
		target.EndLine, target.EndColumn = target.Line, target.Column+len([]rune(target.Symbol))
	}
	area, err := d.span(target)
	if err != nil {
		return nil, err
	}
	reported, _, _, err := d.diagnostics(ctx)
	if err != nil {
		return nil, err
	}
	diagnostics := []json.RawMessage{}
	for _, raw := range reported {
		var entry diagnostic
		if json.Unmarshal(raw, &entry) == nil && overlaps(entry.Range, area) {
			diagnostics = append(diagnostics, raw)
		}
	}
	scope := map[string]any{"diagnostics": diagnostics, "triggerKind": 1}
	if kind != "" {
		scope["only"] = []string{kind}
	}
	var entries []json.RawMessage
	if err := s.request(ctx, "textDocument/codeAction", map[string]any{"textDocument": identifier(d.Path), "range": area, "context": scope}, &entries); err != nil {
		return nil, err
	}
	var actions []codeAction
	for _, raw := range entries {
		var action codeAction
		if json.Unmarshal(raw, &action) != nil || action.Disabled != nil {
			continue
		}
		if kind != "" && action.Kind != "" && action.Kind != kind && !strings.HasPrefix(action.Kind, kind+".") {
			continue
		}
		action.raw = raw
		actions = append(actions, action)
	}
	return actions, nil
}

func (d Document) CodeActions(ctx context.Context, target Target, kind string) ([]Item, error) {
	actions, err := d.actions(ctx, target, kind)
	items := []Item{}
	for _, action := range actions {
		items = append(items, Item{Name: action.Title, Kind: action.Kind, Preferred: action.IsPreferred})
	}
	return items, err
}

func (d Document) CodeAction(ctx context.Context, target Target, kind, title string, execute bool) (Plan, error) {
	actions, err := d.actions(ctx, target, kind)
	if err != nil {
		return Plan{}, err
	}
	if title != "" {
		actions = slices.DeleteFunc(actions, func(action codeAction) bool { return action.Title != title })
	}
	switch len(actions) {
	case 0:
		return Plan{}, fmt.Errorf("no matching code action is available")
	case 1:
	default:
		var titles []string
		for _, action := range actions {
			titles = append(titles, fmt.Sprintf("%q", action.Title))
		}
		return Plan{}, fmt.Errorf("choose one code action by its exact title: %s", strings.Join(titles, ", "))
	}
	s, action := d.session, actions[0]
	if isNull(action.Edit) && s.option("codeActionProvider", "resolveProvider") && !isString(action.Command) {
		var resolved codeAction
		if err := s.request(ctx, "codeAction/resolve", action.raw, &resolved); err != nil {
			return Plan{}, err
		}
		action.Edit = resolved.Edit
		if !isNull(resolved.Command) {
			action.Command = resolved.Command
		}
	}
	planner := s.planner()
	if err := planner.workspace(action.Edit); err != nil {
		return Plan{}, err
	}
	if isNull(action.Command) {
		return planner.plan, nil
	}
	if !execute {
		if len(planner.plan.Operations) > 0 {
			return planner.plan, nil
		}
		return Plan{}, fmt.Errorf("%q runs a server command, so its edits are known only when it is applied", action.Title)
	}
	if len(planner.plan.Operations) > 0 {
		return Plan{}, fmt.Errorf("%q combines edits with a server command, which is not supported", action.Title)
	}
	call := command{Arguments: action.Arguments}
	if isString(action.Command) {
		err = json.Unmarshal(action.Command, &call.Command)
	} else {
		err = json.Unmarshal(action.Command, &call)
	}
	if err != nil {
		return Plan{}, err
	}
	edits, err := s.execute(ctx, call)
	if err != nil {
		return Plan{}, err
	}
	for _, edit := range edits {
		if err := planner.workspace(edit); err != nil {
			return Plan{}, err
		}
	}
	return planner.plan, nil
}

func isString(raw json.RawMessage) bool {
	return len(raw) > 0 && raw[0] == '"'
}

func (s *Session) execute(ctx context.Context, call command) ([]json.RawMessage, error) {
	s.executing.Lock()
	defer s.executing.Unlock()
	collect := func(active bool) []json.RawMessage {
		s.mu.Lock()
		defer s.mu.Unlock()
		edits := s.serverEdits
		s.collecting, s.serverEdits = active, nil
		return edits
	}
	collect(true)
	err := s.request(ctx, "workspace/executeCommand", map[string]any{"command": call.Command, "arguments": call.Arguments}, nil)
	edits := collect(false)
	return edits, err
}

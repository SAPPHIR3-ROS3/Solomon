package session

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

func markup(raw json.RawMessage) string {
	var text string
	if isNull(raw) {
		return ""
	}
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) == nil {
		var values []string
		for _, part := range parts {
			if value := markup(part); value != "" {
				values = append(values, value)
			}
		}
		return strings.Join(values, "\n\n")
	}
	var content struct {
		Value string `json:"value"`
	}
	_ = json.Unmarshal(raw, &content)
	return strings.TrimSpace(content.Value)
}

func (d Document) Hover(ctx context.Context, target Target) ([]Item, error) {
	if err := d.session.require("hover", "hoverProvider"); err != nil {
		return nil, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	var hover struct {
		Contents json.RawMessage `json:"contents"`
	}
	if err := d.session.request(ctx, "textDocument/hover", d.params(at), &hover); err != nil {
		return nil, err
	}
	text := markup(hover.Contents)
	if text == "" {
		return []Item{}, nil
	}
	item := d.session.texts().item(programming.DocumentURI(d.Path), Range{at, at})
	item.Detail = text
	return []Item{item}, nil
}

func (d Document) Signature(ctx context.Context, target Target) ([]Item, error) {
	if err := d.session.require("signature", "signatureHelpProvider"); err != nil {
		return nil, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	places := []Position{at}
	if target.Column <= 0 && target.Symbol != "" {
		end := offset(d.Text, at, d.session.encoding) + len(target.Symbol)
		_, lineEnd, _ := lineBounds(d.Text, at.Line)
		if open := strings.IndexByte(d.Text[min(end, lineEnd):lineEnd], '('); open >= 0 {
			end += open + 1
			places = append(places, position(d.Text, end-1, d.session.encoding))
		}
		places[0] = position(d.Text, min(end, lineEnd), d.session.encoding)
	}
	var help struct {
		Signatures []struct {
			Label         string          `json:"label"`
			Documentation json.RawMessage `json:"documentation"`
		} `json:"signatures"`
		Active int `json:"activeSignature"`
	}
	for _, place := range places {
		if err := d.session.request(ctx, "textDocument/signatureHelp", d.params(place), &help); err != nil {
			return nil, err
		}
		if len(help.Signatures) > 0 {
			break
		}
	}
	items := []Item{}
	for i, signature := range help.Signatures {
		items = append(items, Item{Name: signature.Label, Detail: markup(signature.Documentation), Preferred: i == help.Active})
	}
	return items, nil
}

func (d Document) Completion(ctx context.Context, target Target) ([]Item, error) {
	if err := d.session.require("completion", "completionProvider"); err != nil {
		return nil, err
	}
	at, err := d.resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	if target.Column <= 0 && target.Symbol != "" {
		at = position(d.Text, offset(d.Text, at, d.session.encoding)+len(target.Symbol), d.session.encoding)
	}
	var raw json.RawMessage
	params := d.params(at)
	params["context"] = map[string]any{"triggerKind": 1}
	if err := d.session.request(ctx, "textDocument/completion", params, &raw); err != nil {
		return nil, err
	}
	type entry struct {
		Label         string          `json:"label"`
		Kind          int             `json:"kind"`
		Detail        string          `json:"detail"`
		Documentation json.RawMessage `json:"documentation"`
		InsertText    string          `json:"insertText"`
	}
	var entries []entry
	if !isNull(raw) && json.Unmarshal(raw, &entries) != nil {
		var list struct {
			Items []entry `json:"items"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("invalid completion response: %w", err)
		}
		entries = list.Items
	}
	items := []Item{}
	for _, entry := range entries {
		item := Item{Name: strings.TrimSpace(entry.Label), Kind: label(completionKinds, entry.Kind), Detail: entry.Detail, Message: markup(entry.Documentation)}
		if entry.InsertText != entry.Label {
			item.NewText = entry.InsertText
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Session) publish(params json.RawMessage) {
	var report struct {
		URI         string            `json:"uri"`
		Version     *int              `json:"version"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
	}
	if json.Unmarshal(params, &report) != nil {
		return
	}
	path, ok := programming.DocumentPath(report.URI)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tick++
	s.published[path] = publication{raw: report.Diagnostics, version: report.Version, tick: s.tick, at: time.Now()}
	s.wake()
	s.nudge()
}

func (s *Session) touch(path string) (document, error) {
	s.syncing.Lock()
	defer s.syncing.Unlock()
	open, ok := s.documents[path]
	if !ok {
		return document{}, fmt.Errorf("%s is no longer open", path)
	}
	s.mu.Lock()
	stale := s.changedAt > open.sent && s.changedAt > s.published[path].tick
	s.mu.Unlock()
	if stale {
		if err := s.send(open); err != nil {
			return document{}, s.explain(err)
		}
	}
	return *open, nil
}

func (s *Session) diagnosticRequest(path string) map[string]any {
	params := map[string]any{"textDocument": identifier(path)}
	var provider struct {
		Identifier string `json:"identifier"`
	}
	if json.Unmarshal(s.capabilities["diagnosticProvider"], &provider) == nil && provider.Identifier != "" {
		params["identifier"] = provider.Identifier
	}
	return params
}

func (d Document) diagnostics(ctx context.Context) (reported []json.RawMessage, complete bool, note string, err error) {
	s := d.session
	open, err := s.touch(d.Path)
	if err != nil {
		return nil, false, "", err
	}
	var pulled []json.RawMessage
	if s.supports("diagnosticProvider") {
		var report struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := s.request(ctx, "textDocument/diagnostic", s.diagnosticRequest(d.Path), &report); err != nil {
			return nil, false, "", err
		}
		pulled = report.Items
		complete = s.ready(ctx)
	} else {
		silent := false
		complete = s.wait(ctx, 30*time.Second, func() (bool, time.Duration) {
			if done, delay := s.idle(); !done {
				return false, delay
			}
			latest, ok := s.published[d.Path]
			silent = false
			until := latest.at.Add(500 * time.Millisecond)
			if !ok || latest.tick <= open.sent || latest.version != nil && *latest.version < open.version {
				quiet := 8 * time.Second
				silent = s.analyzed <= open.sent
				if !silent {
					quiet = time.Second
				}
				until = s.settled.Add(quiet)
				if start := open.sentAt.Add(quiet); start.After(until) {
					until = start
				}
			}
			remaining := time.Until(until)
			return remaining <= 0, remaining
		})
		if silent && complete {
			note = fmt.Sprintf("%s reported nothing for %s, so it may be clean or unchecked.", s.Name(), filepath.Base(d.Path))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(pulled, s.published[d.Path].raw...), complete, note, nil
}

func (d Document) Diagnostics(ctx context.Context) ([]Item, bool, string, error) {
	reported, complete, note, err := d.diagnostics(ctx)
	if err != nil {
		return nil, false, "", err
	}
	items, files, seen := []Item{}, d.session.texts(), map[string]bool{}
	for _, raw := range reported {
		var entry diagnostic
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		item := files.item(programming.DocumentURI(d.Path), entry.Range)
		item.Severity, item.Source, item.Message = label(severities, entry.Severity), entry.Source, entry.Message
		if !isNull(entry.Code) {
			item.Code = strings.Trim(string(entry.Code), `"`)
		}
		if item.Severity == "" {
			item.Severity = "error"
		}
		key := fmt.Sprintf("%d:%d:%s", item.Line, item.Column, item.Message)
		if !seen[key] {
			seen[key] = true
			items = append(items, item)
		}
	}
	return items, complete, note, nil
}

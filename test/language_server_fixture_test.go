package test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
)

const languageFixtureArgument = "solomon-language-fixture"

type fixtureServer struct {
	reader   *bufio.Reader
	root     string
	texts    map[string]string
	modified bool
}

func TestLanguageServerFixtureProcess(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-1] != languageFixtureArgument {
		return
	}
	root, _ := os.Getwd()
	server := &fixtureServer{reader: bufio.NewReader(os.Stdin), root: root, texts: map[string]string{}}
	for {
		message := server.read()
		method, _ := message["method"].(string)
		params, _ := message["params"].(map[string]any)
		id, request := message["id"]
		if method == "exit" {
			os.Exit(0)
		}
		if !request {
			server.notification(method, params)
			continue
		}
		result, failure := server.answer(method, params)
		response := map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
		if failure != 0 {
			response = map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": failure, "message": "fixture failure"}}
		}
		server.write(response)
	}
}

func (s *fixtureServer) read() map[string]any {
	data, err := programming.ReadMessage(s.reader)
	if err != nil {
		os.Exit(0)
	}
	var message map[string]any
	if json.Unmarshal(data, &message) != nil {
		os.Exit(2)
	}
	return message
}

func (s *fixtureServer) write(message any) {
	data, _ := json.Marshal(message)
	if programming.WriteMessage(os.Stdout, data) != nil {
		os.Exit(3)
	}
}

func (s *fixtureServer) uri(name string) string {
	return programming.DocumentURI(filepath.Join(s.root, name))
}

func (s *fixtureServer) notification(method string, params map[string]any) {
	document, _ := params["textDocument"].(map[string]any)
	uri, _ := document["uri"].(string)
	switch method {
	case "textDocument/didOpen":
		s.texts[uri], _ = document["text"].(string)
		s.publish(uri, document["version"])
	case "textDocument/didChange":
		s.texts[uri], _ = params["contentChanges"].([]any)[0].(map[string]any)["text"].(string)
		s.publish(uri, document["version"])
	case "workspace/didChangeWatchedFiles":
		for _, change := range params["changes"].([]any) {
			entry := change.(map[string]any)
			s.texts["watched"] += fmt.Sprintf("%s:%v;", filepath.Base(entry["uri"].(string)), entry["type"])
		}
	}
}

func (s *fixtureServer) publish(uri string, version any) {
	if _, err := os.Stat(filepath.Join(s.root, "pushes")); err != nil {
		return
	}
	s.write(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics", "params": map[string]any{
		"uri": uri, "version": version, "diagnostics": []any{map[string]any{"range": fixtureRange(0, 0, 1), "message": fmt.Sprintf("%d %s", os.Getpid(), s.texts[uri])}},
	}})
}

func fixtureEdit(line, start, end int, text string) map[string]any {
	return map[string]any{"range": fixtureRange(line, start, end), "newText": text}
}

func fixtureRange(line, start, end int) map[string]any {
	return map[string]any{"start": map[string]any{"line": line, "character": start}, "end": map[string]any{"line": line, "character": end}}
}

func (s *fixtureServer) answer(method string, params map[string]any) (any, int) {
	document, _ := params["textDocument"].(map[string]any)
	uri, _ := document["uri"].(string)
	switch method {
	case "initialize":
		if _, err := os.Stat(filepath.Join(s.root, "pushes")); err == nil {
			return map[string]any{"capabilities": map[string]any{"textDocumentSync": 2, "hoverProvider": true, "renameProvider": true}}, 0
		}
		return map[string]any{"capabilities": map[string]any{
			"positionEncoding": "utf-8", "textDocumentSync": 1, "hoverProvider": true, "definitionProvider": true,
			"referencesProvider": map[string]any{}, "renameProvider": true, "signatureHelpProvider": map[string]any{},
			"codeActionProvider": map[string]any{"resolveProvider": true}, "diagnosticProvider": map[string]any{},
			"documentFormattingProvider": false,
		}}, 0
	case "textDocument/hover":
		return map[string]any{"contents": map[string]any{"kind": "plaintext", "value": s.texts[uri] + s.texts["watched"]}}, 0
	case "textDocument/definition":
		target, _ := os.ReadFile(filepath.Join(s.root, "target.txt"))
		return map[string]any{"uri": programming.DocumentURI(strings.TrimSpace(string(target))), "range": fixtureRange(0, 0, 3)}, 0
	case "textDocument/references":
		if !s.modified {
			s.modified = true
			return nil, -32801
		}
		return []any{map[string]any{"uri": uri, "range": map[string]any{"start": params["position"], "end": params["position"]}}}, 0
	case "textDocument/signatureHelp":
		fmt.Fprintln(os.Stderr, "fixture crashed on purpose")
		os.Exit(4)
	case "textDocument/diagnostic":
		return map[string]any{"kind": "full", "items": []any{map[string]any{"range": fixtureRange(0, 0, 3), "severity": 2, "code": "W1", "source": "fixture", "message": "careful"}}}, 0
	case "textDocument/rename":
		return s.rename(params["newName"].(string))
	case "textDocument/codeAction":
		if len(params["context"].(map[string]any)["diagnostics"].([]any)) != 1 {
			return []any{}, 0
		}
		return []any{
			map[string]any{"title": "Lazy", "kind": "quickfix"},
			map[string]any{"title": "Command", "kind": "refactor", "command": map[string]any{"title": "Command", "command": "fixture.apply"}},
		}, 0
	case "codeAction/resolve":
		if params["title"] != "Lazy" {
			return params, 0
		}
		params["edit"] = map[string]any{"changes": map[string]any{s.uri("one.fixture"): []any{fixtureEdit(0, 0, 3, "lazy")}}}
		return params, 0
	case "workspace/executeCommand":
		s.write(map[string]any{"jsonrpc": "2.0", "id": "edit", "method": "workspace/applyEdit", "params": map[string]any{
			"edit": map[string]any{"changes": map[string]any{s.uri("one.fixture"): []any{fixtureEdit(0, 0, 3, "command")}}},
		}})
		for {
			reply := s.read()
			if reply["id"] == "edit" {
				if result, _ := reply["result"].(map[string]any); result["applied"] != true {
					return nil, -32000
				}
				return nil, 0
			}
		}
	}
	return nil, 0
}

func (s *fixtureServer) rename(name string) (any, int) {
	edit := func(uri string, edits ...any) map[string]any {
		return map[string]any{"textDocument": map[string]any{"uri": uri, "version": nil}, "edits": edits}
	}
	first := edit(s.uri("one.fixture"), fixtureEdit(0, 0, 3, name))
	changes := []any{first}
	switch name {
	case "outside":
		target, _ := os.ReadFile(filepath.Join(s.root, "target.txt"))
		changes = append(changes, edit(programming.DocumentURI(strings.TrimSpace(string(target))), fixtureEdit(0, 0, 3, name)))
	case "resources":
		changes = append(changes,
			map[string]any{"kind": "rename", "oldUri": s.uri("one.fixture"), "newUri": s.uri("moved/one.fixture")},
			edit(s.uri("moved/one.fixture"), fixtureEdit(1, 0, 0, "tail")),
			map[string]any{"kind": "create", "uri": s.uri("created.fixture")},
			edit(s.uri("created.fixture"), fixtureEdit(0, 0, 0, "created")),
			map[string]any{"kind": "delete", "uri": s.uri("two.fixture")},
		)
	case "overlap":
		changes = []any{edit(s.uri("one.fixture"), fixtureEdit(0, 0, 3, "a"), fixtureEdit(0, 2, 4, "b"))}
	case "blocked":
		changes = append(changes,
			map[string]any{"kind": "delete", "uri": s.uri("two.fixture")},
			map[string]any{"kind": "create", "uri": s.uri("target.txt/nested.fixture")},
		)
	}
	return map[string]any{"documentChanges": changes}, 0
}

func fixtureProject(t *testing.T) string {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	language := config.ProgrammingLanguage{Name: "Fixture", Mode: "custom", Command: []string{executable, "-test.run=^TestLanguageServerFixtureProcess$", "--", languageFixtureArgument}}
	if _, err := config.UpdateProgrammingLanguage("fixture", language, true); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.fixture")
	if err := os.WriteFile(outside, []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return writeProject(t, map[string]string{"one.fixture": "one é two\n", "two.fixture": "one\n", "target.txt": outside + "\n"})
}

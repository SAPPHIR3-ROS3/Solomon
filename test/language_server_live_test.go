package test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

type languageResult struct {
	Server      string         `json:"server"`
	Items       []session.Item `json:"items"`
	Count       int            `json:"count"`
	Truncated   bool           `json:"truncated"`
	Incomplete  bool           `json:"incomplete"`
	Approximate bool           `json:"approximate"`
	Applied     bool           `json:"applied"`
	Files       []string       `json:"files"`
	Note        string         `json:"note"`
}

func queryLanguage(env *agenttools.Env, args map[string]any) (languageResult, error) {
	args["intent"] = "exercise the language server"
	raw, err := json.Marshal(args)
	if err != nil {
		return languageResult{}, err
	}
	value, err := execDeferredToolForTest(env, tooling.Invocation{Name: "languageServer", Args: raw})
	if err != nil {
		return languageResult{}, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return languageResult{}, err
	}
	var result languageResult
	return result, json.Unmarshal(data, &result)
}

func mustQueryLanguage(t *testing.T, env *agenttools.Env, args map[string]any) languageResult {
	t.Helper()
	result, err := queryLanguage(env, args)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return result
}

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func liveLanguageServer(t *testing.T, language string) {
	t.Helper()
	server := programming.Resolve(language, config.ProgrammingLanguage{Mode: "auto"})
	if !server.Available || exec.Command(server.Command[0], "--version").Run() != nil {
		t.Skipf("no working language server for %s", language)
	}
	setSolomonHome(t, t.TempDir())
	t.Cleanup(broker.Close)
}

func locations(items []session.Item) []string {
	var result []string
	for _, item := range items {
		result = append(result, item.Path+":"+strconv.Itoa(item.Line))
	}
	slices.Sort(result)
	return result
}

func TestLanguageServerLiveClangd(t *testing.T) {
	liveLanguageServer(t, "cpp")
	root := writeProject(t, map[string]string{
		"shape.h":               "#pragma once\nstruct Shape {\n  virtual int area() const = 0;\n};\nint total(const Shape &shape);\n",
		"shape.cpp":             "#include \"shape.h\"\nint total(const Shape &shape) { return shape.area(); }\n",
		"main.cpp":              "#include \"shape.h\"\nstruct Square : Shape {\n  int area() const override { return 4; }\n};\nint main() { Square square; /* 😀 */ return total(square); }\n",
		"compile_commands.json": "[]",
	})
	commands, _ := json.Marshal([]map[string]any{
		{"directory": root, "file": "main.cpp", "arguments": []string{"clang++", "-std=c++17", "-c", "main.cpp"}},
		{"directory": root, "file": "shape.cpp", "arguments": []string{"clang++", "-std=c++17", "-c", "shape.cpp"}},
	})
	if err := os.WriteFile(filepath.Join(root, "compile_commands.json"), commands, 0o644); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root}
	for _, check := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"action": "definition", "path": "main.cpp", "line": 5, "symbol": "total"}, "shape.cpp:2"},
		{map[string]any{"action": "declaration", "path": "main.cpp", "line": 5, "symbol": "total"}, "shape.h:5"},
		{map[string]any{"action": "typeDefinition", "path": "main.cpp", "line": 5, "symbol": "square"}, "main.cpp:2"},
		{map[string]any{"action": "implementation", "path": "shape.h", "symbol": "area"}, "main.cpp:3"},
		{map[string]any{"action": "references", "path": "shape.h", "symbol": "total"}, "main.cpp:5 shape.cpp:2 shape.h:5"},
		{map[string]any{"action": "incomingCalls", "path": "shape.h", "symbol": "total"}, "main.cpp:5"},
		{map[string]any{"action": "supertypes", "path": "main.cpp", "symbol": "Square"}, "shape.h:2"},
		{map[string]any{"action": "subtypes", "path": "shape.h", "symbol": "Shape"}, "main.cpp:2"},
	} {
		result := mustQueryLanguage(t, env, check.args)
		if got := strings.Join(locations(result.Items), " "); got != check.want || result.Incomplete {
			t.Errorf("%v: got %q (%+v), want %q", check.args, got, result, check.want)
		}
	}
	if found := mustQueryLanguage(t, env, map[string]any{"action": "workspaceSymbols", "language": "cpp", "query": "Square"}); !slices.Contains(locations(found.Items), "main.cpp:2") {
		t.Errorf("workspace symbols: %+v", found)
	}
	if hover := mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "main.cpp", "line": 5, "symbol": "total"}); len(hover.Items) != 1 || !strings.Contains(hover.Items[0].Detail, "total") {
		t.Errorf("hover: %+v", hover)
	}
	if signature := mustQueryLanguage(t, env, map[string]any{"action": "signature", "path": "main.cpp", "line": 5, "symbol": "total"}); len(signature.Items) != 1 || !strings.Contains(signature.Items[0].Name, "shape") {
		t.Errorf("signature: %+v", signature)
	}
	if completion := mustQueryLanguage(t, env, map[string]any{"action": "completion", "path": "main.cpp", "line": 5, "symbol": "total"}); !slices.ContainsFunc(completion.Items, func(item session.Item) bool { return strings.HasPrefix(item.Name, "total") }) {
		t.Errorf("completion: %+v", completion)
	}
	if symbols := mustQueryLanguage(t, env, map[string]any{"action": "symbols", "path": "main.cpp"}); len(symbols.Items) != 3 || symbols.Items[1].Container != "Square" {
		t.Errorf("symbols: %+v", symbols)
	}
	if clean := mustQueryLanguage(t, env, map[string]any{"action": "diagnostics", "path": "."}); clean.Count != 0 || clean.Incomplete {
		t.Errorf("diagnostics: %+v", clean)
	}
	preview := mustQueryLanguage(t, env, map[string]any{"action": "rename", "path": "shape.h", "symbol": "total", "newName": "sum"})
	if preview.Applied || len(preview.Files) != 3 {
		t.Fatalf("rename preview: %+v", preview)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "shape.cpp")); !strings.Contains(string(text), "total") {
		t.Fatal("the preview changed a file")
	}
	if applied := mustQueryLanguage(t, env, map[string]any{"action": "rename", "path": "shape.h", "symbol": "total", "newName": "sum", "apply": true}); !applied.Applied {
		t.Fatalf("rename: %+v", applied)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "main.cpp")); !strings.Contains(string(text), "/* 😀 */ return sum(square);") {
		t.Fatalf("renamed source: %s", text)
	}
	if err := os.WriteFile(filepath.Join(root, "shape.h"), []byte("#pragma once\nstruct Shape {\n  virtual int area() const = 0;\n};\nint sum(const Shape &shape, int extra);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken := mustQueryLanguage(t, env, map[string]any{"action": "diagnostics", "path": "main.cpp"})
	if !slices.ContainsFunc(broken.Items, func(item session.Item) bool { return item.Severity == "error" && item.Line == 5 }) {
		t.Fatalf("diagnostics missed a change in another file: %+v", broken)
	}
	if err := os.WriteFile(filepath.Join(root, "main.cpp"), []byte("int main() { int value = 1 return value; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	actions := mustQueryLanguage(t, env, map[string]any{"action": "codeActions", "path": "main.cpp", "kind": "quickfix"})
	if len(actions.Items) == 0 {
		t.Fatalf("code actions: %+v", actions)
	}
	if fixed := mustQueryLanguage(t, env, map[string]any{"action": "codeAction", "path": "main.cpp", "title": actions.Items[0].Name, "apply": true}); !fixed.Applied {
		t.Fatalf("code action: %+v", fixed)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "main.cpp")); string(text) != "int main() { int value = 1; return value; }\n" {
		t.Fatalf("fixed source: %s", text)
	}
	if formatted := mustQueryLanguage(t, env, map[string]any{"action": "format", "path": "main.cpp", "apply": true}); !formatted.Applied {
		t.Fatalf("format: %+v", formatted)
	}
	if status := mustQueryLanguage(t, env, map[string]any{"action": "status"}); !slices.ContainsFunc(status.Items, func(item session.Item) bool { return item.Name == "cpp" && item.Kind == "running" }) {
		t.Fatalf("status: %+v", status)
	}
}

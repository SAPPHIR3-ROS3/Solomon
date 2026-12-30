package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/textual"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestTextualDescriptions(t *testing.T) {
	for name, check := range map[string]struct{ language, source, signature, documentation string }{
		"go":     {"go", "package a\n\n// other\n\n// Sell sells.\n//\n// Twice.\n//go:noinline\nfunc Sell(\n\ta int,\n) error {\n", "func Sell(\n\ta int,\n) error", "Sell sells.\n\nTwice."},
		"block":  {"typescript", "/**\n * Sells.\n * @param a item\n */\n@Injectable()\nexport function Sell(a: string): void {\n", "export function Sell(a: string): void", "Sells.\n@param a item"},
		"python": {"python", "TEXT = \"\"\"\nraw\n\"\"\"\n# above\n@cached\ndef Sell(a,\n         b):\n    \"\"\"Sells.\n\n    Twice.\n    \"\"\"\n", "def Sell(a,\n         b)", "Sells.\n\nTwice."},
		"hash":   {"ruby", "#!/usr/bin/ruby\n# Sells.\ndef Sell(a)\nend\n", "def Sell(a)", "Sells."},
		"rust":   {"rust", "/// Sells.\n#[inline]\npub fn Sell(a: i32) -> i32 {\n", "pub fn Sell(a: i32) -> i32", "Sells."},
		"none":   {"go", "// far\n\nvar x = 1\nfunc Sell() {}\n", "func Sell() {}", ""},
	} {
		for _, declared := range textual.Declarations(check.source, check.language) {
			if declared.Name != "Sell" {
				continue
			}
			signature, documentation := textual.Describe(check.source, check.language, declared)
			if signature != check.signature || documentation != check.documentation {
				t.Errorf("%s:\n got %q %q\nwant %q %q", name, signature, documentation, check.signature, check.documentation)
			}
		}
	}
}

func TestTextualCallers(t *testing.T) {
	for language, check := range map[string]struct{ source, want string }{
		"go":          {"package a\n\nfunc Sell() {}\n\n// Sell() in a comment\nfunc (s *Shop) Run(\n\ta int,\n) {\n\tif a > 0 {\n\t\tSell()\n\t} else {\n\t\t*s = Sell()\n\t}\n\tvalue := Sell\n}\n\nvar (\n\tall = Sell()\n)\n\nfunc one() { Sell() }\n", "Run 10,12; - 18; one 21"},
		"python":      {"def Sell():\n    return Sell()\n\ntry:\n    Sell()\nexcept Error:\n    pass\n\nclass Shop:\n    total = Sell()\n    def run(self):\n        \"\"\"Sell() here\"\"\"\n        try:\n            Sell()\n        finally:\n            Sell()\n", "Sell 2; - 5; - 10; run 14,16"},
		"typescript":  {"import { Sell } from './a';\nconst make = () => {\n  const later = () => {\n    Sell<number>(1);\n  };\n};\nclass Shop {\n  run() {\n    return [Sell(2), Sell(3)];\n  }\n}\nSell(4);\n", "make 4; run 9; - 12"},
		"cpp":         {"int Sell(int);\nint Shop::run(int a,\n    int b)\n{\n#ifdef X\n  switch (a) {\n  default:\n    return Sell(a);\n  }\n#endif\n}\n", "run 8"},
		"shellscript": {"run() {\n  Sell one\n}\nSell two\n", "run 2; - 4"},
	} {
		var got []string
		for _, caller := range textual.Callers(check.source, language, "Sell") {
			name := caller.Name
			if name == "" {
				name = "-"
			}
			got = append(got, name+" "+strings.ReplaceAll(strings.Trim(fmt.Sprint(caller.Lines), "[]"), " ", ","))
		}
		if strings.Join(got, "; ") != check.want {
			t.Errorf("%s:\n got %s\nwant %s", language, strings.Join(got, "; "), check.want)
		}
	}
	for column, want := range map[int]string{5: "", 7: "Outer", 16: "Inner", 19: "Outer", 40: ""} {
		if got := textual.CallAt("Outer(Inner(1, 2), 3)", column); got != want {
			t.Errorf("column %d: %q, want %q", column, got, want)
		}
	}
}

func TestTextualImplementations(t *testing.T) {
	for language, check := range map[string]struct{ source, want string }{
		"typescript": {"class A extends Base<Item> implements Other {}\ninterface B extends Other, Base {}\nclass C<T extends Base> {}\nclass D extends Item<Base> {}\nclass Base {}\n", "A B"},
		"java":       {"public class A<T extends Base>\n    extends Other\n    implements Base {\n}\nrecord B(Base base) implements Other {}\n", "A"},
		"python":     {"class A(Other, models.Base):\n    pass\nclass B(metaclass=Base):\n    pass\nclass C:\n    x = Base()\nclass D(\n    Base,\n):\n    pass\n", "A D"},
		"cpp":        {"class A : public ns::Base {\n};\nstruct B final : Other {\n  Base base;\n};\n", "A"},
		"csharp":     {"class A : Other, Base where T : X {}\nclass B<T> where T : Other {}\n", "A"},
		"kotlin":     {"class A(val x: Base) : Other()\nclass B(val x: Int) : Base(x) {\n}\n", "B"},
		"ruby":       {"class A < Base\nend\nclass B # < Base\nend\n", "A"},
		"rust":       {"impl<T: Other> Base<T> for A<T> {\n}\nunsafe impl ns::Base for ns::B {}\nimpl Base {}\nimpl Other for C {}\n", "A B"},
		"dart":       {"class A extends Other with Base {}\nclass B {}\n", "A"},
		"go":         {"type A struct {\n\tBase\n}\n", ""},
	} {
		var got []string
		for _, declared := range textual.Implementations(check.source, language, "Base") {
			got = append(got, declared.Name)
		}
		if strings.Join(got, " ") != check.want {
			t.Errorf("%s: got %q, want %q", language, strings.Join(got, " "), check.want)
		}
	}
}

func textProject(t *testing.T, files map[string]string) string {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	t.Cleanup(broker.Close)
	for _, id := range []string{"go", "typescript"} {
		if _, err := config.UpdateProgrammingLanguage(id, config.ProgrammingLanguage{Name: id, Mode: "fallback"}, true); err != nil {
			t.Fatal(err)
		}
	}
	return writeProject(t, files)
}

func installTool(t *testing.T, directory, name string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestLanguageServerDescribesFromText(t *testing.T) {
	env := &agenttools.Env{ProjRoot: textProject(t, map[string]string{
		"a/shop.go": "package a\n\n// Sell sells.\nfunc Sell(a int) int { return a }\n\nfunc run() {\n\tprintln(Sell(1))\n}\n",
		"b/shop.go": "package b\n\nfunc Sell() {}\n\nvar Price = 1\n",
		"c.ts":      "interface Base {}\nclass Shop implements Base {}\nfunction make() {}\n",
	})}
	hover := mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "a/shop.go", "line": 7, "symbol": "Sell"})
	if len(hover.Items) != 2 || hover.Items[0].Detail != "func Sell(a int) int { return a }\n\nSell sells." || !hover.Approximate {
		t.Fatalf("hover: %+v", hover)
	}
	if hover = mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "b/shop.go", "line": 3}); len(hover.Items) != 1 || hover.Items[0].Path != "b/shop.go" {
		t.Fatalf("hover on a declaration: %+v", hover)
	}
	signature := mustQueryLanguage(t, env, map[string]any{"action": "signature", "path": "a/shop.go", "line": 7, "column": 15})
	if len(signature.Items) == 0 || !strings.HasPrefix(signature.Items[0].Name, "func Sell(a int)") || !signature.Items[0].Preferred {
		t.Fatalf("signature: %+v", signature)
	}
	if signature = mustQueryLanguage(t, env, map[string]any{"action": "signature", "path": "b/shop.go", "symbol": "Price"}); len(signature.Items) != 0 || !strings.Contains(signature.Note, "no declaration of Price") {
		t.Fatalf("signature of a variable: %+v", signature)
	}
	callers := mustQueryLanguage(t, env, map[string]any{"action": "incomingCalls", "path": "a/shop.go", "line": 4})
	if len(callers.Items) != 1 || callers.Items[0].Name != "run" || fmt.Sprint(callers.Items[0].Lines) != "[7]" {
		t.Fatalf("callers: %+v", callers)
	}
	implementations := mustQueryLanguage(t, env, map[string]any{"action": "implementation", "path": "c.ts", "symbol": "Base"})
	if len(implementations.Items) != 1 || implementations.Items[0].Name != "Shop" {
		t.Fatalf("implementations: %+v", implementations)
	}
	for want, args := range map[string]map[string]any{
		"cannot find implementations in go": {"action": "implementation", "path": "a/shop.go", "symbol": "Sell"},
		"make is not a type":                {"action": "implementation", "path": "c.ts", "symbol": "make"},
	} {
		if _, err := queryLanguage(env, args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
}

func TestLanguageServerPreviewsRenameFromText(t *testing.T) {
	files := map[string]string{
		"a.go": "package a\n\n// Sell sells.\nfunc Sell() {\n\tlocal := 1\n\t_ = local\n}\n",
		"b.go": "package a\n\nfunc Buy() { Sell(); Resell() }\n\nfunc other(local int) {}\n",
	}
	root := textProject(t, files)
	env := &agenttools.Env{ProjRoot: root}
	preview := mustQueryLanguage(t, env, map[string]any{"action": "rename", "path": "a.go", "line": 4, "newName": "Buy"})
	var got []string
	for _, item := range preview.Items {
		if item.Text != "Sell" || item.NewText != "Buy" || item.Detail == "" || item.Source != textual.Source {
			t.Fatalf("item: %+v", item)
		}
		got = append(got, fmt.Sprintf("%s:%d:%d %s", item.Path, item.Line, item.Column, item.Kind))
	}
	if strings.Join(got, ", ") != "a.go:3:4 comment, a.go:4:6 declaration, b.go:3:14 code" || preview.Applied || !preview.Approximate || strings.Join(preview.Files, " ") != "a.go b.go" {
		t.Fatalf("preview: %v %+v", got, preview)
	}
	for _, want := range []string{"nothing was changed: 3 occurrences of Sell in 2 files (1 declarations, 1 in code, 1 in comments)", "Buy is already used in 1 files, for example b.go"} {
		if !strings.Contains(preview.Note, want) {
			t.Errorf("missing %q in %q", want, preview.Note)
		}
	}
	if local := mustQueryLanguage(t, env, map[string]any{"action": "rename", "path": "a.go", "symbol": "local", "newName": "own"}); len(local.Items) != 2 || strings.Join(local.Files, " ") != "a.go" {
		t.Fatalf("local rename: %+v", local)
	}
	for want, args := range map[string]map[string]any{
		"never applied":    {"action": "rename", "path": "a.go", "symbol": "Sell", "newName": "Trade", "apply": true},
		"not a plain name": {"action": "rename", "path": "a.go", "symbol": "Sell", "newName": "a b"},
		"already":          {"action": "rename", "path": "a.go", "symbol": "Sell", "newName": "Sell"},
	} {
		if _, err := queryLanguage(env, args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	for name, text := range files {
		if fixtureText(t, root, name) != text {
			t.Errorf("%s was changed", name)
		}
	}
}

func TestLanguageServerSuggestsCommands(t *testing.T) {
	root := textProject(t, map[string]string{
		"svc/go.mod":        "module svc\n",
		"svc/in/a b.go":     "package in\n",
		"web/tsconfig.json": "{}\n",
		"web/src/x.ts":      "let x = 1\n",
	})
	tools := t.TempDir()
	t.Setenv("PATH", tools)
	installTool(t, tools, "go")
	installTool(t, filepath.Join(root, "web", "node_modules", ".bin"), "tsc")
	env := &agenttools.Env{ProjRoot: root}
	fail := func(ctx context.Context, args map[string]any) string {
		t.Helper()
		args["intent"] = "check"
		raw, _ := json.Marshal(args)
		env.AllowDeferredTools = true
		_, err := agenttools.Exec(ctx, env, "agent", tooling.Invocation{Name: "languageServer", Args: raw})
		if err == nil {
			t.Fatalf("%v succeeded", args)
		}
		return err.Error()
	}
	ctx := context.Background()
	extension := ""
	if runtime.GOOS == "windows" {
		extension = ".exe"
	}
	for _, check := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"action": "diagnostics", "path": "svc/in/a b.go"}, "with its usual approval: go vet -C svc ./in"},
		{map[string]any{"action": "diagnostics", "path": "."}, "go vet -C svc ./... ; or web/node_modules/.bin/tsc" + extension + " --noEmit -p web"},
		{map[string]any{"action": "format", "path": "svc/in/a b.go", "line": 1}, "None of the usual command line tools is installed either: gofmt"},
	} {
		if got := fail(ctx, check.args); !strings.HasSuffix(got, check.want) {
			t.Errorf("%v:\n got %s\nwant %s", check.args, got, check.want)
		}
	}
	installTool(t, tools, "gofmt")
	format := map[string]any{"action": "format", "path": "svc/in/a b.go", "line": 1}
	if got := fail(ctx, format); !strings.HasSuffix(got, "gofmt -d 'svc/in/a b.go'") {
		t.Errorf("format preview: %s", got)
	}
	format["apply"] = true
	if got := fail(ctx, format); !strings.HasSuffix(got, "gofmt -w 'svc/in/a b.go'") {
		t.Errorf("format: %s", got)
	}
	format["apply"] = false
	readOnly := usage.WithPolicy(ctx, usage.Policy{Level: "read-only", Root: root, Files: "workspace"})
	if got := fail(readOnly, format); strings.Contains(got, "gofmt") {
		t.Errorf("read only suggests a command: %s", got)
	}
	if suggestion := programming.FormatCommands("rust", root, filepath.Join(root, "it's.rs"), false); len(suggestion.Commands) != 0 || strings.Join(suggestion.Missing, "") != "rustfmt" {
		t.Errorf("rust: %+v", suggestion)
	}
}

func TestLanguageServerSuggestsNothingAfterRefusal(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	language := config.ProgrammingLanguage{Name: "Go", Mode: "custom", Command: []string{os.Args[0]}}
	if _, err := config.UpdateProgrammingLanguage("go", language, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	t.Setenv("PATH", tools)
	installTool(t, tools, "gofmt")
	ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: "ask", Root: root, Files: "workspace", Approve: func(context.Context, usage.Request) error {
		return errors.New("denied by the user")
	}})
	_, err := agenttools.Exec(ctx, &agenttools.Env{ProjRoot: root, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "languageServer", Args: json.RawMessage(`{"action":"diagnostics","path":"a.go","intent":"check"}`)})
	if err == nil || !strings.Contains(err.Error(), "denied by the user") || strings.Contains(err.Error(), "gofmt") {
		t.Fatalf("refusal: %v", err)
	}
}

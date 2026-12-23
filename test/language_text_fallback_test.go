package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/textual"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestTextualDeclarations(t *testing.T) {
	for language, check := range map[string]struct{ source, want string }{
		"go": {"package main\n\n// func ignored() {}\ntype Server[T any] struct {\n\tname string\n}\n\nconst (\n\tFirst = iota\n\tSecond\n)\n\nfunc (s *Server[T]) Run() error {\n\tvalue, err := load()\n\treturn err\n}\n\nfunc main() {}\n",
			"struct Server 4:6, constant First 9:2, constant Second 10:2, method Server.Run 13:21, variable value 14:2 local, function main 18:6"},
		"python": {"import os\nLIMIT = 3\nclass Shop(Base):\n    \"\"\"A shop.\n    class of things\n    \"\"\"\n    async def sell(self, item):\n        total = item == 1\n        return total\n",
			"variable LIMIT 2:1, class Shop 3:7, function sell 7:15, variable total 8:9 local"},
		"typescript": {"export interface Item { id: string }\nexport type Id = string;\nexport default class Shop {\n  private async sell(item: Item): Promise<void> {\n    if (item) {\n      const total = 1;\n    }\n  }\n}\nexport const make = () => 1;\nexport function* walk<T>() {}\n",
			"interface Item 1:18, type Id 2:13, class Shop 3:22, method sell 4:17, constant total 6:13 local, constant make 10:14, function walk 11:18"},
		"rust": {"#[derive(Debug)]\npub(crate) struct Shop<T> {}\nimpl<T> Shop<T> {\n    pub const fn new() -> Self { let mut x = 1; }\n}\npub trait Sell {}\nmacro_rules! sell { () => {} }\npub enum Kind { A }\n",
			"struct Shop 2:19, function new 4:18, interface Sell 6:11, function sell 7:14, enum Kind 8:10"},
		"cpp": {"#include <x>\n#define LIMIT 3\nstruct Item;\nenum class Kind { A };\nclass Shop : public Base {\n  struct Item *item;\n  Item other(1, 2);\n};\nstatic std::vector<int> Shop::sell(int a,\n    int b) {\n  return make(a);\n  else run(b);\n}\nint price(int);\n",
			"constant LIMIT 2:9, enum Kind 4:12, class Shop 5:7, function sell 9:31, function price 14:5"},
		"java": {"public final class Shop<T> extends Base {\n    @Override public List<String> sell(int a) {\n        return new Foo(a);\n    }\n    void stop();\n}\npublic record Item(int id) {}\n",
			"class Shop 1:20, function sell 2:35, function stop 5:10, struct Item 7:15"},
		"kotlin":      {"data class Item(val id: Int)\nfun <T> List<T>.first(): T {\n    val x = 1\n}\nobject Shop\n", "class Item 1:12, function first 2:17, variable x 3:9 local, class Shop 5:8"},
		"ruby":        {"module Store\n  class Shop < Base\n    def self.sell(a)\n    end\n  end\nend\n", "module Store 1:8, class Shop 2:9, function sell 3:14"},
		"shellscript": {"LIMIT=3\nsell() {\n  echo hi\n}\nfunction stop {\n}\n", "variable LIMIT 1:1, function sell 2:1, function stop 5:10"},
		"markdown":    {"class of things (x)\n", ""},
	} {
		var got []string
		for _, declared := range textual.Declarations(check.source, language) {
			name := declared.Name
			if declared.Container != "" {
				name = declared.Container + "." + name
			}
			line := fmt.Sprintf("%s %s %d:%d", declared.Kind, name, declared.Line, declared.Column)
			if declared.Local {
				line += " local"
			}
			got = append(got, line)
		}
		if strings.Join(got, ", ") != check.want {
			t.Errorf("%s:\n got %s\nwant %s", language, strings.Join(got, ", "), check.want)
		}
	}
}

func TestLanguageServerFallsBackToText(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	t.Cleanup(broker.Close)
	for _, id := range []string{"go", "python"} {
		if _, err := config.UpdateProgrammingLanguage(id, config.ProgrammingLanguage{Name: id, Mode: "fallback"}, true); err != nil {
			t.Fatal(err)
		}
	}
	root := writeProject(t, map[string]string{
		"b/use.go":     "package b\n\nvar é, _ = Sell(), Seller{}\n",
		"a/shop.go":    "package a\n\nfunc Sell() int { return 1 }\n\ntype Seller struct{}\n",
		"a/other.go":   "package a\n\nfunc Sell(resold int) {}\n",
		"sell.py":      "def Sell():\n    pass\n",
		".gitignore":   "ignored\n",
		"ignored/x.go": "package x\nfunc Sell() {}\n",
	})
	env := &agenttools.Env{ProjRoot: root}
	places := func(args map[string]any) string {
		t.Helper()
		result := mustQueryLanguage(t, env, args)
		if !result.Approximate || !strings.Contains(result.Note, "Approximate text matches") {
			t.Fatalf("the result is not marked as approximate: %+v", result)
		}
		var found []string
		for _, item := range result.Items {
			if item.Source != textual.Source || item.Text == "" {
				t.Fatalf("unmarked item: %+v", item)
			}
			found = append(found, fmt.Sprintf("%s:%d:%d", item.Path, item.Line, item.Column))
		}
		return strings.Join(found, " ")
	}
	for _, check := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"action": "definition", "path": "a/shop.go", "line": 3}, "a/shop.go:3:6 a/other.go:3:6"},
		{map[string]any{"action": "definition", "path": "b/use.go", "line": 3, "column": 20}, "a/shop.go:5:6"},
		{map[string]any{"action": "references", "path": "b/use.go", "symbol": "a.Sell"}, "b/use.go:3:12 a/other.go:3:6 a/shop.go:3:6"},
		{map[string]any{"action": "symbols", "path": "a/shop.go"}, "a/shop.go:3:6 a/shop.go:5:6"},
		{map[string]any{"action": "workspaceSymbols", "language": "go", "query": "seller"}, "a/shop.go:5:6"},
		{map[string]any{"action": "definition", "path": "sell.py", "symbol": "Sell"}, "sell.py:1:5"},
	} {
		if got := places(check.args); got != check.want {
			t.Errorf("%v:\n got %s\nwant %s", check.args, got, check.want)
		}
	}
	for want, args := range map[string]map[string]any{
		"no language server for go": {"action": "completion", "path": "a/shop.go", "line": 3},
		"is not on line 1":          {"action": "references", "path": "a/shop.go", "line": 1, "symbol": "Sell"},
		"is unknown":                {"action": "symbols", "path": ".gitignore"},
	} {
		if _, err := queryLanguage(env, args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
}

func TestLanguageServerFallbackNeedsNoApproval(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	for _, level := range []string{"read-only", "ask"} {
		ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: level, Root: root, Files: "workspace", Approve: func(context.Context, usage.Request) error {
			return errors.New("denied by the user")
		}})
		for action, works := range map[string]bool{"references": true, "rename": true, "completion": false} {
			raw, _ := json.Marshal(map[string]any{"action": action, "path": "one.fixture", "symbol": "one", "newName": "x", "intent": "check"})
			result, err := agenttools.Exec(ctx, &agenttools.Env{ProjRoot: root, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "languageServer", Args: raw})
			if (err == nil) != works {
				t.Fatalf("%s %s: %v %v", level, action, result, err)
			}
			if data, _ := json.Marshal(result); works && !strings.Contains(string(data), `"count":2`) {
				t.Fatalf("%s: %s", level, data)
			}
		}
	}
}

package test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp/argtypes"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
)

const issueSchema = `{
	"type": "object",
	"required": ["repo_name", "labels", "author"],
	"$defs": {
		"Person": {"type": "object", "required": ["name"], "properties": {"name": {"type": "string"}, "manager": {"$ref": "#/$defs/Person"}}},
		"Severity": {"type": "string", "enum": ["low", "high"], "description": "Impact level"}
	},
	"properties": {
		"repo_name": {"type": "string", "description": "Target\nrepository", "minLength": 1},
		"labels": {"type": "array", "items": {"type": "string", "enum": ["bug", "docs"]}},
		"author": {"$ref": "#/$defs/Person"},
		"reviewers": {"type": "array", "items": {"type": "object", "required": ["id"], "properties": {"id": {"type": "integer"}, "note": {"type": "string"}}}},
		"severity": {"$ref": "#/$defs/Severity"},
		"draft": {"type": "boolean", "default": true},
		"limit": {"anyOf": [{"type": "integer", "maximum": 9}, {"type": "null"}], "default": null},
		"milestone": {"type": ["string", "null"]},
		"target": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
		"meta": {"type": "object", "additionalProperties": {"type": "number"}}
	}
}`

func issueTool(t *testing.T, name, schema string) compile.MCPToolBinding {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(schema), &decoded); err != nil {
		t.Fatal(err)
	}
	return compile.MCPToolBinding{ExposedName: "MCP.github." + name, ServerName: "github", ToolName: name, Schema: decoded}
}

func TestMCPArgumentDeclarationKeepsTheSchema(t *testing.T) {
	declaration := argtypes.Bind([]argtypes.Tool{issueTool(t, "create_issue", issueSchema)})[0].Declaration()
	for _, want := range []string{
		`RepoName string ` + "`json:\"repo_name\"`" + ` // required. Target repository {"minLength":1}`,
		`Labels []string ` + "`json:\"labels\"`" + ` // required. {"items":{"enum":["bug","docs"]}}`,
		`Author sdk.mcp.create_issue_args_Person ` + "`json:\"author\"`",
		`Manager *sdk.mcp.create_issue_args_Person ` + "`json:\"manager,omitzero\"`",
		`Reviewers []sdk.mcp.create_issue_args_reviewers_item`,
		`Severity *string ` + "`json:\"severity,omitzero\"`" + ` // {"description":"Impact level","enum":["low","high"]}`,
		`Draft *bool ` + "`json:\"draft,omitzero\"`" + ` // {"default":true}`,
		`Limit *int ` + "`json:\"limit,omitzero\"`" + ` // {"maximum":9}`,
		`Milestone any ` + "`json:\"milestone,omitzero\"`" + ` // {"type":["string","null"]}`,
		`Target any ` + "`json:\"target,omitzero\"`" + ` // {"oneOf":[{"type":"string"},{"type":"integer"}]}`,
		`Meta map[string]float64 `,
	} {
		if !strings.Contains(declaration, want) {
			t.Errorf("missing %q in:\n%s", want, declaration)
		}
	}
}

func TestMCPArgumentsFallBackToMap(t *testing.T) {
	for name, schema := range map[string]string{
		"no schema":           `null`,
		"no properties":       `{"type":"object","properties":{}}`,
		"open object":         `{"type":"object","properties":{"a":{"type":"string"}},"additionalProperties":true}`,
		"alternative objects": `{"type":"object","properties":{"a":{"type":"string"}},"oneOf":[{"properties":{"b":{"type":"string"}}}]}`,
		"unknown required":    `{"type":"object","properties":{"a":{"type":"string"}},"required":["b"]}`,
		"unencodable name":    `{"type":"object","properties":{"a,b":{"type":"string"}}}`,
		"hidden definitions":  `{"type":"object","properties":{"a":{"anyOf":[{"$ref":"#/$defs/X"},{"type":"string"}]}},"$defs":{"X":{"type":"integer"}}}`,
	} {
		binding := argtypes.Bind([]argtypes.Tool{issueTool(t, "search", schema)})[0]
		if binding.Args != nil || binding.Call() != "sdk.mcp.search(intent, args)" {
			t.Errorf("%s: got %s\n%s", name, binding.Call(), binding.Declaration())
		}
	}
	bindings := argtypes.Bind([]argtypes.Tool{
		issueTool(t, "search", `{"properties":{"a":{"type":"string"}}}`),
		issueTool(t, "search_args", `{"properties":{"a":{"type":"string"}}}`),
	})
	if bindings[0].Args != nil || bindings[1].Args == nil {
		t.Error("a type name that is also a tool name must use the map")
	}
}

func buildMCPScript(body string, tools ...compile.MCPToolBinding) ([]byte, error) {
	return compile.BuildWASM(compile.Options{Source: "package main\n\nimport \"sdk\"\n\nfunc main() {\n" + body + "\n}\n", MCPTools: tools})
}

func TestMCPArgumentMistakesFailAtCompileTime(t *testing.T) {
	tool := issueTool(t, "create_issue", issueSchema)
	valid := `RepoName: "solomon", Labels: []string{"bug"}, Author: sdk.mcp.create_issue_args_Person{Name: "Ada"}`
	for name, test := range map[string]struct{ body, want string }{
		"wrong type":              {`sdk.mcp.create_issue("create", sdk.mcp.create_issue_args{` + valid + `, Draft: new("yes")})`, "main.go:6:"},
		"unknown field":           {`sdk.mcp.create_issue("create", sdk.mcp.create_issue_args{` + valid + `, Titel: "x"})`, "unknown field Titel in struct literal of type sdk.mcp.create_issue_args"},
		"map instead of struct":   {`sdk.mcp.create_issue("create", map[string]any{"repo_name": "solomon"})`, "as sdk.mcp.create_issue_args value"},
		"missing required":        {`sdk.mcp.create_issue("create", sdk.mcp.create_issue_args{RepoName: "solomon"})`, `missing required field Author ("author")`},
		"empty arguments":         {`sdk.mcp.create_issue("create", sdk.mcp.create_issue_args{})`, `missing required field RepoName`},
		"missing required nested": {`_ = []sdk.mcp.create_issue_args_reviewers_item{{Note: new("x")}}`, `missing required field Id`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := buildMCPScript(test.body, tool)
			if err == nil {
				t.Fatal("expected a compile error")
			}
			message, signatures, _ := strings.Cut(err.Error(), "MCP signatures used by this script:")
			if !strings.Contains(message, test.want) || strings.Contains(message, "sdk_mcp_") || !strings.Contains(signatures, "type sdk.mcp.create_issue_args struct") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestTypedMCPCallsReportSyntaxErrorsAndMissingImports(t *testing.T) {
	tool := issueTool(t, "search", `{"required":["q"],"properties":{"q":{"type":"string"}}}`)
	_, err := buildMCPScript("sdk.mcp.search(\"find\", sdk.mcp.search_args{Q: \"\\d\"})", tool)
	if err == nil || !strings.Contains(err.Error(), "unknown escape sequence") || !strings.Contains(err.Error(), "sdk.mcp.search") {
		t.Fatalf("unexpected error: %v", err)
	}
	src := "package main\nfunc main() { _, _ = sdk.mcp.search(\"find\", sdk.mcp.search_args{Q: \"x\"}) }"
	if _, err := compile.BuildWASM(compile.Options{Source: src, MCPTools: []compile.MCPToolBinding{tool}}); err != nil {
		t.Fatal(err)
	}
}

func TestTypedMCPCallsSendTheRemoteArguments(t *testing.T) {
	parent.CloseGlobal()
	t.Cleanup(parent.CloseGlobal)
	wasm, err := buildMCPScript(`
	var args sdk.mcp.create_issue_args
	args = sdk.mcp.create_issue_args{
		RepoName:  "solomon",
		Labels:    []string{},
		Author:    sdk.mcp.create_issue_args_Person{Name: "Ada", Manager: &sdk.mcp.create_issue_args_Person{Name: "Bob"}},
		Reviewers: []sdk.mcp.create_issue_args_reviewers_item{{Id: 7}},
		Draft:     new(false),
		Limit:     new(0),
	}
	if _, err := sdk.mcp.create_issue("create", args); err != nil { panic(err) }
	if _, err := sdk.mcp.github_create_issue("qualified", sdk.mcp.github_create_issue_args(args)); err != nil { panic(err) }
	if _, err := sdk.mcp.lookup("untyped", map[string]any{"q": "x"}); err != nil { panic(err) }`,
		issueTool(t, "create_issue", issueSchema), issueTool(t, "lookup", `{"type":"object"}`))
	if err != nil {
		t.Fatal(err)
	}
	client, err := parent.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var names []string
	var sent []map[string]any
	done, err := client.Run(context.Background(), wasm, "agent", func(_ context.Context, name string, raw json.RawMessage) (json.RawMessage, error) {
		var args map[string]any
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		names = append(names, name)
		sent = append(sent, args)
		return json.RawMessage(`{}`), nil
	})
	if err != nil || done.Error != "" {
		t.Fatalf("run failed: %v %s", err, done.Error)
	}
	if want := []string{"MCP.github.create_issue", "MCP.github.create_issue", "MCP.github.lookup"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("called %v", names)
	}
	want := map[string]any{
		"intent": "create", "repo_name": "solomon", "labels": []any{}, "draft": false, "limit": 0.0,
		"author":    map[string]any{"name": "Ada", "manager": map[string]any{"name": "Bob"}},
		"reviewers": []any{map[string]any{"id": 7.0}},
	}
	if !reflect.DeepEqual(sent[0], want) {
		t.Fatalf("sent %#v", sent[0])
	}
	if sent[1]["intent"] != "qualified" || sent[2]["q"] != "x" {
		t.Fatalf("sent %#v", sent[1:])
	}
}

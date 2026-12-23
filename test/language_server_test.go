package test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/run"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func fixtureText(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLanguageServerQueriesFollowDiskAndPermissions(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	env := &agenttools.Env{ProjRoot: root}
	hover := func() string {
		return mustQueryLanguage(t, env, map[string]any{"action": "hover", "path": "one.fixture", "line": 1}).Items[0].Detail
	}
	if text := hover(); text != "one é two" {
		t.Fatalf("opened text: %q", text)
	}
	for name, text := range map[string]string{"one.fixture": "changed\n", "three.fixture": "new\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(root, "two.fixture")); err != nil {
		t.Fatal(err)
	}
	text := hover()
	for _, want := range []string{"changed\n", "one.fixture:2;", "three.fixture:1;", "two.fixture:3;"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "one.fixture"), []byte("one é two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	references := mustQueryLanguage(t, env, map[string]any{"action": "references", "path": "one.fixture", "line": 1, "symbol": "two"})
	if len(references.Items) != 1 || references.Items[0].Column != 7 || references.Items[0].Text != "one é two" {
		t.Fatalf("references: %+v", references)
	}
	definition := mustQueryLanguage(t, env, map[string]any{"action": "definition", "path": "one.fixture", "line": 1})
	if len(definition.Items) != 1 || !filepath.IsAbs(definition.Items[0].Path) || definition.Items[0].Text != "" {
		t.Fatalf("a file outside the boundary was quoted: %+v", definition)
	}
	system := &agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessSystem}
	if definition = mustQueryLanguage(t, system, map[string]any{"action": "definition", "path": "one.fixture", "line": 1}); definition.Items[0].Text != "secret" {
		t.Fatalf("definition: %+v", definition)
	}
	diagnostics := mustQueryLanguage(t, env, map[string]any{"action": "diagnostics", "path": "."})
	if diagnostics.Count != 2 || diagnostics.Items[0].Severity != "warning" || diagnostics.Items[0].Code != "W1" {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	for _, check := range []struct {
		env  *agenttools.Env
		args map[string]any
		want string
	}{
		{env, map[string]any{"action": "hover", "path": "../outside.fixture", "line": 1}, "outside the file access boundary"},
		{&agenttools.Env{ProjRoot: root, FileAccess: agenttools.FileAccessNone}, map[string]any{"action": "status"}, "Files is none"},
		{env, map[string]any{"action": "format", "path": "one.fixture"}, "does not support format"},
		{env, map[string]any{"action": "hover", "path": "target.txt", "line": 1}, "pass language"},
		{env, map[string]any{"action": "hover", "path": "one.fixture", "line": 9}, "line 9 is outside"},
		{env, map[string]any{"action": "hover", "path": "one.fixture", "line": 1, "symbol": "missing"}, "is not on line 1"},
		{env, map[string]any{"action": "nonsense"}, "unknown action"},
		{env, map[string]any{"action": "signature", "path": "one.fixture", "line": 1}, "fixture crashed on purpose"},
	} {
		if _, err := queryLanguage(check.env, check.args); err == nil || !strings.Contains(err.Error(), check.want) {
			t.Errorf("%v: %v, want %q", check.args, err, check.want)
		}
	}
	if text := hover(); text != "one é two" {
		t.Fatalf("the server was not restarted after a crash: %q", text)
	}
}

func TestLanguageServerUsesStoredFileNames(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	if err := os.MkdirAll(filepath.Join(root, "Nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Nested", "three.fixture"), []byte("three\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := &agenttools.Env{ProjRoot: root}
	paths := map[string]string{"one.fixture": "one.fixture", "Nested/three.fixture": "Nested/three.fixture"}
	if _, err := os.Stat(filepath.Join(root, "ONE.fixture")); err == nil {
		paths["ONE.fixture"], paths["nested/Three.fixture"] = "one.fixture", "Nested/three.fixture"
	}
	for path, want := range paths {
		found := mustQueryLanguage(t, env, map[string]any{"action": "references", "path": path, "line": 1, "column": 1})
		if len(found.Items) != 1 || filepath.ToSlash(found.Items[0].Path) != want {
			t.Errorf("%s: %+v, want %s", path, found.Items, want)
		}
	}
}

func TestLanguageServerAppliesWorkspaceEdits(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	var changes []filechanges.Change
	var recorded []string
	env := &agenttools.Env{
		ProjRoot:          root,
		RecordFileChanges: func(changed []filechanges.Change, _ []filechanges.Commit) { changes = append(changes, changed...) },
		CheckpointRecordEdit: func(kind, path, destination string, content []byte) {
			recorded = append(recorded, kind+" "+filepath.Base(path)+" "+strings.ReplaceAll(string(content), "\n", "|"))
		},
	}
	rename := func(name string, apply bool) (languageResult, error) {
		return queryLanguage(env, map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": name, "apply": apply})
	}
	for name, want := range map[string]string{"outside": "outside the file access boundary", "overlap": "overlapping edits", "blocked": syscall.ENOTDIR.Error()} {
		if _, err := rename(name, true); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", name, err, want)
		}
		if one, two := fixtureText(t, root, "one.fixture"), fixtureText(t, root, "two.fixture"); one != "one é two\n" || two != "one\n" {
			t.Fatalf("%s left a partial edit: %q %q", name, one, two)
		}
	}
	if len(recorded) != 0 {
		t.Fatalf("failed edits reached the checkpoint: %v", recorded)
	}
	preview, err := rename("resources", false)
	if err != nil || preview.Applied || len(preview.Files) != 4 || preview.Items[0].NewText != "resources" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	if _, err := os.Stat(filepath.Join(root, "moved")); !os.IsNotExist(err) {
		t.Fatal("the preview touched the project")
	}
	if applied, err := rename("resources", true); err != nil || !applied.Applied {
		t.Fatalf("apply: %+v %v", applied, err)
	}
	if moved, created := fixtureText(t, root, "moved/one.fixture"), fixtureText(t, root, "created.fixture"); moved != "resources é two\ntail" || created != "created" {
		t.Fatalf("applied text: %q %q", moved, created)
	}
	for _, name := range []string{"one.fixture", "two.fixture"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", name)
		}
	}
	want := "patch one.fixture resources é two|, rename one.fixture resources é two|, patch one.fixture resources é two|tail, create created.fixture , patch created.fixture created, delete two.fixture "
	if got := strings.Join(recorded, ", "); got != want {
		t.Fatalf("checkpoint: %q", got)
	}
	if len(changes) == 0 {
		t.Fatal("file changes were not recorded")
	}
}

func TestLanguageServerKeepsLineEndings(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	env := &agenttools.Env{ProjRoot: root}
	for text, want := range map[string]string{"one two\r\n\r\n": "a\r\nb two\r\n\r\n", "one two\n\n": "a\nb two\n\n"} {
		if err := os.WriteFile(filepath.Join(root, "one.fixture"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if applied, err := queryLanguage(env, map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": "a\nb", "apply": true}); err != nil || !applied.Applied {
			t.Fatalf("rename: %+v %v", applied, err)
		}
		if got := fixtureText(t, root, "one.fixture"); got != want {
			t.Fatalf("renamed text: %q, want %q", got, want)
		}
	}
}

func TestLanguageServerCodeActions(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	env := &agenttools.Env{ProjRoot: root}
	action := func(title string, apply bool) (languageResult, error) {
		return queryLanguage(env, map[string]any{"action": "codeAction", "path": "one.fixture", "line": 1, "title": title, "apply": apply})
	}
	if actions := mustQueryLanguage(t, env, map[string]any{"action": "codeActions", "path": "one.fixture"}); len(actions.Items) != 2 {
		t.Fatalf("actions: %+v", actions)
	}
	if preview, err := action("Lazy", false); err != nil || preview.Applied || preview.Items[0].NewText != "lazy" {
		t.Fatalf("lazy preview: %+v %v", preview, err)
	}
	if _, err := action("Command", false); err == nil || !strings.Contains(err.Error(), "only when it is applied") {
		t.Fatalf("a preview ran a server command: %v", err)
	}
	if _, err := action("Missing", true); err == nil {
		t.Fatal("a missing action succeeded")
	}
	if applied, err := action("Command", true); err != nil || !applied.Applied {
		t.Fatalf("command: %+v %v", applied, err)
	}
	if text := fixtureText(t, root, "one.fixture"); text != "command é two\n" {
		t.Fatalf("command edit: %q", text)
	}
}

func TestLanguageServerUsagePolicy(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	var mu sync.Mutex
	var requests []usage.Request
	call := func(level string, args map[string]any) error {
		ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: level, Root: root, Files: "workspace", Approve: func(_ context.Context, request usage.Request) error {
			mu.Lock()
			defer mu.Unlock()
			requests = append(requests, request)
			return nil
		}})
		args["intent"] = "check permissions"
		raw, _ := json.Marshal(args)
		_, err := agenttools.Exec(ctx, &agenttools.Env{ProjRoot: root, AllowDeferredTools: true}, "agent", tooling.Invocation{Name: "languageServer", Args: raw})
		return err
	}
	hover := map[string]any{"action": "hover", "path": "one.fixture", "line": 1}
	if err := call("read-only", hover); err == nil || !strings.Contains(err.Error(), "read only") {
		t.Fatalf("read-only started a server: %v", err)
	}
	if err := call("read-only", map[string]any{"action": "status"}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := call("ask-execution", hover); err != nil {
			t.Fatal(err)
		}
	}
	if len(requests) != 1 || !requests[0].Host || !strings.Contains(string(requests[0].Arguments), languageFixtureArgument) {
		t.Fatalf("a host server needs exactly one approval: %+v", requests)
	}
	if err := call("ask-execution", map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": "plain", "apply": true}); err != nil {
		t.Fatal(err)
	}
	if err := call("read-only", map[string]any{"action": "rename", "path": "one.fixture", "line": 1, "newName": "again", "apply": true}); err == nil {
		t.Fatal("read-only applied a rename")
	}
	if text := fixtureText(t, root, "one.fixture"); text != "plain é two\n" {
		t.Fatalf("renamed text: %q", text)
	}
}

func TestLanguageServerSDK(t *testing.T) {
	root := fixtureProject(t)
	t.Cleanup(broker.Close)
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main

import (
	"fmt"
	"sdk"
)

func main() {
	references, err := sdk.References("one.fixture", 1, "two", "find uses")
	if err != nil {
		panic(err)
	}
	diagnostics, err := sdk.Diagnostics("one.fixture", "check the file")
	if err != nil {
		panic(err)
	}
	result, err := sdk.RenameSymbol("one.fixture", 1, "one", "sdk", "rename the symbol")
	if err != nil {
		panic(err)
	}
	preview, err := sdk.LanguageServer(sdk.LanguageRequest{Action: "rename", Path: "one.fixture", Line: 1, NewName: "later"}, "preview a rename")
	if err != nil {
		panic(err)
	}
	fmt.Print(references[0].Column, diagnostics[0].Message, result.Applied, result.Files, preview.Applied)
}`})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	runner, err := run.NewRunner(ctx, operationsCaller{env: &agenttools.Env{ProjRoot: root, AllowDeferredTools: true}}, run.Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer runner.Close(ctx)
	output, err := runner.Run(ctx, wasm)
	if err != nil || !strings.Contains(output, "careful") || !strings.Contains(output, "[one.fixture]") {
		t.Fatalf("SDK execution: %q %v", output, err)
	}
	if text := fixtureText(t, root, "one.fixture"); text != "sdk é two\n" {
		t.Fatalf("renamed text: %q", text)
	}
}

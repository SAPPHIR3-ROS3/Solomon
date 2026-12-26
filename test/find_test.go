package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestFind_filesGlob(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := json.Marshal(map[string]any{"pattern": "*.go", "files": true, "intent": "list Go files"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := execDeferredToolForTest(&agenttools.Env{ProjRoot: dir}, tooling.Invocation{Name: "find", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	matches, _ := m["matches"].([]string)
	if len(matches) != 1 || matches[0] != "a.go" {
		t.Fatalf("matches: %v", matches)
	}
}

func TestFind_textSearch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("func RegisterTool() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := json.Marshal(map[string]any{"pattern": "RegisterTool", "files": false, "intent": "find tool registrations"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := execDeferredToolForTest(&agenttools.Env{ProjRoot: dir}, tooling.Invocation{Name: "find", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	s, _ := m["output"].(string)
	if s == "" || !strings.Contains(s, "RegisterTool") {
		t.Fatalf("output: %q", s)
	}
}

func TestFind_respectsGitignore(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("skip.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "skip.txt"), []byte("needle"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.go"), []byte("needle\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, err := json.Marshal(map[string]any{"pattern": "needle", "files": false, "intent": "find matching text"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := execDeferredToolForTest(&agenttools.Env{ProjRoot: root}, tooling.Invocation{Name: "find", Args: args})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	s, _ := m["output"].(string)
	if strings.Contains(s, "skip.txt") {
		t.Fatalf("gitignored file in output: %q", s)
	}
	if !strings.Contains(s, "keep.go") {
		t.Fatalf("expected keep.go in output: %q", s)
	}
}

func TestFindFilesRespectsScopedGitignore(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		".gitignore":                 "/src/root.log\n*.tmp\n",
		"src/nested/.gitignore":      "*.log\n!keep.tmp\n",
		"src/nested/deeper/skip.log": "",
		"src/nested/deeper/keep.txt": "",
		"src/nested/keep.tmp":        "",
		"src/nested/skip.log":        "",
		"src/root.log":               "",
		"src/sibling/keep.log":       "",
		"src/.hidden":                "",
	} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	projectRoot := root
	alias := filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(root, alias); err == nil {
		projectRoot = alias
	}
	out, err := execDeferredToolForTest(&agenttools.Env{ProjRoot: projectRoot}, tooling.Invocation{
		Name: "find", Args: json.RawMessage(`{"pattern":"**/*","path":"src","files":true,"intent":"list files"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	matches := out.(map[string]any)["matches"].([]string)
	got := strings.Join(matches, " ")
	for _, path := range []string{"nested/deeper/keep.txt", "nested/keep.tmp", "sibling/keep.log", ".hidden"} {
		if !strings.Contains(got, path) {
			t.Errorf("missing %s in %v", path, matches)
		}
	}
	if strings.Contains(got, "skip.log") || strings.Contains(got, "root.log") {
		t.Fatalf("ignored file in %v", matches)
	}
}

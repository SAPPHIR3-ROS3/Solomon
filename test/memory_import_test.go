package test

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"os"
	"path/filepath"
	"testing"
)

func TestMemoryImports(t *testing.T) {
	for _, app := range []string{"claude-code", "codex", "chatgpt", "claude"} {
		t.Run(app, func(t *testing.T) {
			setSolomonHome(t, t.TempDir())
			ctx := t.Context()
			dir := t.TempDir()
			t.Setenv("CODEX_HOME", dir)
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			for path, data := range map[string]string{"projects/p/memory/n.md": "---\nmetadata:\n  type: feedback\n---\nUse Go", "memories/MEMORY.md": "### learnings\n- Use Go"} {
				name := filepath.Join(dir, path)
				if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			req := memory.ImportRequest{App: app, Text: "rule: Use Go\nrule: Use Go\nfact: sk-1234567890abcdefghijklmnop"}
			p, err := memory.Import(ctx, req)
			if err != nil || len(p.Items) != 1 || p.Saved != 0 {
				t.Fatal(p, err)
			}
			req.Confirm = "wrong"
			if _, err := memory.Import(ctx, req); err == nil {
				t.Fatal("accepted stale preview")
			}
			req.Confirm = p.Token
			for _, want := range []int{1, 0} {
				result, err := memory.Import(ctx, req)
				if err != nil || result.Saved != want {
					t.Fatal(result, err)
				}
			}
			view, err := memory.Browse(ctx)
			if err != nil || len(view.Waiting) != 1 || view.Waiting[0].Text != "Use Go" {
				t.Fatal(view, err)
			}
		})
	}
}

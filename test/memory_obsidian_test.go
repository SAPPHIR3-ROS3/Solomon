package test

import (
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemoryObsidian(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	ctx := t.Context()
	a := save(t, "one", "source-a", memory.Entry{Text: "First note", Room: "topic"})
	b := save(t, "two", "source-b", memory.Entry{Text: "Second note", Room: "topic"})
	if _, err := memory.Connect(ctx, memory.Scope{AllProjects: true}, a.ID, b.ID, "related"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if n, err := memory.ExportObsidian(ctx, dir); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	path := filepath.Join(dir, "w", "topic", a.ID+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "source-a") || !strings.Contains(string(data), "[["+b.ID+"]]") {
		t.Fatal(string(data))
	}
	if err := os.Remove(filepath.Join(filepath.Dir(path), b.ID+".md")); err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(data), "First note", "New note", 1)
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		if n, err := memory.ImportObsidian(ctx, dir); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	page, err := memory.Open(ctx, a.ID)
	if err != nil || page.Memory.Text != "New note" || len(page.Versions) != 1 {
		t.Fatal(page, err)
	}
	if _, err := memory.Open(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
}

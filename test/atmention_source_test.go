package test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
)

func TestExpandDocumentPreservesSourceSyntax(t *testing.T) {
	dir := t.TempDir()
	sources := map[string]string{
		"app.py":   "@cache\n@routes.get('/items')\ndef items(): ...",
		"app.ts":   "@cache\nclass App {}",
		"App.java": "@cache\nclass App {}",
		"app.css":  "@media screen { body { color: red } }",
		"app.rb":   "@cache = {}",
		"app.php":  "<?php @cache();",
		"app.sql":  "SELECT @cache",
		"Makefile": "\t@cache",
	}
	files := map[string]string{
		"guide.md":  "See @notes.txt",
		"notes.txt": "Nested documentation.",
	}
	for _, name := range []string{"cache", "media"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range sources {
		files[name] = source
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			notify := atmention.NewNotifier()
			got, err := atmention.ExpandDocument(context.Background(), "@"+name, filepath.Join(dir, "AGENTS.md"), dir, notify)
			want := "@" + name + "\n\n--- file " + name + " ---\n" + source
			if err != nil || got != want || len(notify.Messages()) != 0 {
				t.Fatalf("got %q, error %v, notifications %v", got, err, notify.Messages())
			}
		})
	}
	got, err := atmention.ExpandDocument(context.Background(), "@guide.md", "", dir, nil)
	if err != nil || !strings.Contains(got, "--- file notes.txt ---\nNested documentation.") {
		t.Fatalf("nested documentation: %q, error %v", got, err)
	}
}

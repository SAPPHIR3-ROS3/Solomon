package test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl/editor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
)

func TestDroppedMediaPathsBecomeAttachments(t *testing.T) {
	dir := t.TempDir()
	clip, picture, notes := filepath.Join(dir, "my clip.mp4"), filepath.Join(dir, "shot.png"), filepath.Join(dir, "notes.txt")
	copyVideoFixture(t, "h264.mp4", clip)
	icon, err := os.ReadFile("../icon.png")
	if err != nil {
		t.Fatal(err)
	}
	if len(icon) > 5<<20 {
		t.Fatal("the icon exceeds the image limit")
	}
	if err := os.WriteFile(picture, icon, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	for _, item := range []struct{ paste, want string }{
		{clip, "[img-0] "},
		{"'" + clip + "' '" + picture + "' ", "[img-1] [img-2] "},
		{notes, notes},
		{"look at " + picture, "look at " + picture},
		{clip + "\n" + notes, clip + "\n" + notes},
		{filepath.Join(dir, "missing.png"), filepath.Join(dir, "missing.png")},
	} {
		input := editor.NewMultilineEditorForTest(editor.Host{PastedMedia: rt.PastedMediaForTest}, nil, []string{""}, 0, 0, 200)
		input.InsertPaste(item.paste)
		if input.String() != item.want {
			t.Fatalf("pasted %q, got %q", item.paste, input.String())
		}
	}
	if len(rt.Session.ImageFiles) != 3 {
		t.Fatalf("attachments: %v", rt.Session.ImageFiles)
	}
	for _, path := range rt.Session.ImageFiles {
		if !images.FileHasImagePayload(path) {
			t.Fatalf("%s is not readable", path)
		}
	}
}

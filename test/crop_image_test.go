package test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/imagegen"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
)

func TestCropRectDefaultsToLargestCenteredWindow(t *testing.T) {
	bounds := image.Rect(0, 0, 1536, 1024)
	for _, tc := range []struct {
		opts imagegen.CropOptions
		want image.Rectangle
	}{
		{imagegen.CropOptions{Aspect: imagegen.Aspect{W: 1, H: 1}, CenterX: .5, CenterY: .5}, image.Rect(256, 0, 1280, 1024)},
		{imagegen.CropOptions{Aspect: imagegen.Aspect{W: 16, H: 9}, CenterX: .5, CenterY: .5}, image.Rect(0, 80, 1536, 944)},
		{imagegen.CropOptions{Aspect: imagegen.Aspect{W: 1, H: 1}, CenterX: 0, CenterY: .5}, image.Rect(0, 0, 1024, 1024)},
		{imagegen.CropOptions{Aspect: imagegen.Aspect{W: 1, H: 1}, CenterX: .9, CenterY: .2, Width: 400}, image.Rect(1136, 5, 1536, 405)},
	} {
		got, err := imagegen.CropRect(bounds, tc.opts)
		if err != nil || got != tc.want {
			t.Errorf("CropRect(%+v) = %v %v, want %v", tc.opts, got, err, tc.want)
		}
	}
	if _, err := imagegen.CropRect(bounds, imagegen.CropOptions{Aspect: imagegen.Aspect{W: 1, H: 1}, CenterX: .5, CenterY: .5, Width: 1100}); err == nil || !strings.Contains(err.Error(), "1024") {
		t.Fatalf("expected the maximum width in the error, got %v", err)
	}
	if _, err := imagegen.CropRect(bounds, imagegen.CropOptions{Aspect: imagegen.Aspect{W: 1, H: 1}, CenterX: 1.5, CenterY: .5}); err == nil {
		t.Fatal("expected an out of range center to fail")
	}
}

func TestCropImageToolKeepsNewFileInChat(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: t.TempDir(), ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	src := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	src.Set(150, 100, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(env.ProjRoot, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.ProjRoot, "images", "fox.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := runImageTool(t, env, "cropImage", map[string]any{"path": "images/fox.png", "aspectRatio": "1:1", "intent": "square crop"})
	if err != nil {
		t.Fatal(err)
	}
	if result["path"] != "chat://fox-1x1.png" || result["width"] != 200 || result["height"] != 200 || result["x"] != 50 || result["y"] != 0 {
		t.Fatalf("unexpected result %v", result)
	}
	if _, attachments := images.TakeToolAttachments(result); len(attachments) != 1 || !attachments[0].Generated {
		t.Fatalf("expected a generated attachment, got %+v", attachments)
	}
	again, err := runImageTool(t, env, "cropImage", map[string]any{"path": "images/fox.png", "aspectRatio": "1:1", "center": []float64{0, 0}, "width": 50, "intent": "corner crop"})
	if err != nil || again["path"] != "chat://fox-1x1-2.png" || again["x"] != 0 || again["width"] != 50 {
		t.Fatalf("unexpected second crop %v %v", again, err)
	}
	if _, err := runImageTool(t, env, "cropImage", map[string]any{"path": "images/fox.png", "aspectRatio": "1:1", "outputPath": "images/fox.png", "intent": "overwrite"}); err == nil || !strings.Contains(err.Error(), "exportMedia") {
		t.Fatalf("expected a hint to exportMedia, got %v", err)
	}
}

func TestCropImageToolReportsRelativePathUnderSymlinkedRoot(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "fox.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	setSolomonHome(t, t.TempDir())
	env := &tools.Env{Cfg: config.EmptyRoot(), ProjRoot: link, ProjHex: widgetTestProject, ChatID: "chat-1", AllowDeferredTools: true, ParentToolName: "orchestrate"}
	result, err := runImageTool(t, env, "cropImage", map[string]any{"path": "fox.png", "aspectRatio": "1:1", "intent": "square crop"})
	if err != nil {
		t.Fatal(err)
	}
	if result["path"] != "chat://fox-1x1.png" {
		t.Fatalf("path = %v", result["path"])
	}
	if content, _ := result["content"].(string); strings.Contains(content, real) {
		t.Fatalf("content leaks the resolved root: %s", content)
	}
}

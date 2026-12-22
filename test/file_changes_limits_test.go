package test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
)

func sparseTestFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.WriteFile(path, []byte("text\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func compareAround(t *testing.T, root string, targets []string, change func()) []filechanges.Change {
	t.Helper()
	before, err := filechanges.CapturePaths(root, targets)
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
	change()
	after, err := before.CaptureAfter(targets)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	changes, err := filechanges.Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func TestFileChangesDoNotCopyLargeFiles(t *testing.T) {
	temp, root := t.TempDir(), t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, temp)
	}
	video := filepath.Join(root, "video.mp4")
	sparseTestFile(t, video, 1<<30)
	sparseTestFile(t, filepath.Join(root, "same.img"), 1<<30)
	started := time.Now()
	changes := compareAround(t, root, nil, func() {
		var copied int64
		_ = filepath.Walk(temp, func(_ string, info os.FileInfo, err error) error {
			if err == nil && info.Mode().IsRegular() {
				copied += info.Size()
			}
			return nil
		})
		if copied > 1<<20 {
			t.Fatalf("copied %d bytes", copied)
		}
		sparseTestFile(t, video, 1<<30+1)
	})
	if len(changes) != 1 || changes[0].Name != "video.mp4" || !changes[0].Binary {
		t.Fatalf("changes: %+v", changes)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("large files took %s", elapsed)
	}
}

func TestFileChangesSkipLargeFoldersOutsideGit(t *testing.T) {
	root, folder := t.TempDir(), t.TempDir()
	for i := range 10_100 {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("%d.txt", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	note := filepath.Join(root, "note.txt")
	changes := compareAround(t, root, []string{folder, note}, func() {
		for i := range 9_000 {
			if err := os.Remove(filepath.Join(folder, fmt.Sprintf("%d.txt", i))); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(note, []byte("own\n"), 0600); err != nil {
			t.Fatal(err)
		}
	})
	if len(changes) != 1 || changes[0].Name != "note.txt" || changes[0].Added != 1 {
		t.Fatalf("changes: %d %+v", len(changes), changes[:min(len(changes), 3)])
	}
}

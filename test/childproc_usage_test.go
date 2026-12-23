package test

import (
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The hardened Windows daemon runs with a token its children must not inherit,
// so code it can reach starts processes only through internal/childproc.
func TestWindowsProcessesStartThroughChildproc(t *testing.T) {
	root := repositoryRootForTestLayout(t)
	direct := regexp.MustCompile(`\bexec\.Command(Context)?\(|\bos\.StartProcess\(|\bwindows\.CreateProcess(AsUser)?\(|\.SysProcAttr = &syscall\.SysProcAttr\{[^}]`)
	target := build.Default
	target.GOOS = "windows"
	for _, dir := range []string{"internal", "cmd/solomon"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "childproc" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			if match, err := target.MatchFile(filepath.Dir(path), entry.Name()); err != nil || !match {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for number, line := range strings.Split(string(data), "\n") {
				if direct.MatchString(line) {
					t.Errorf("%s:%d starts a process without internal/childproc: %s", path, number+1, strings.TrimSpace(line))
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

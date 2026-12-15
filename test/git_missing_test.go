package test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/desktopgit"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestGitReadsWithoutExecutableReportNonRepository(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", t.TempDir())

	status, err := server.GitStatusForTest(root)
	if err != nil || status.IsRepo {
		t.Fatalf("status = %+v, err = %v", status, err)
	}
	branches, err := server.GitBranchesForTest(root)
	if err != nil || branches.IsRepo {
		t.Fatalf("branches = %+v, err = %v", branches, err)
	}
	history, err := server.GitHistoryForTest(root)
	if err != nil || history.IsRepo {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
	worktrees, err := server.GitWorktreesForTest(root)
	if err != nil || len(worktrees.Worktrees) != 0 {
		t.Fatalf("worktrees = %+v, err = %v", worktrees, err)
	}
}

func TestGitReadsWithoutExecutableInRepositoryReportMissingGit(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())

	for _, dir := range []string{root, nested} {
		if _, err := server.GitStatusForTest(dir); !errors.Is(err, desktopgit.ErrGitMissing) {
			t.Fatalf("status err = %v", err)
		}
		if _, err := server.GitBranchesForTest(dir); !errors.Is(err, desktopgit.ErrGitMissing) {
			t.Fatalf("branches err = %v", err)
		}
		if _, err := server.GitHistoryForTest(dir); !errors.Is(err, desktopgit.ErrGitMissing) {
			t.Fatalf("history err = %v", err)
		}
		if _, err := server.GitWorktreesForTest(dir); !errors.Is(err, desktopgit.ErrGitMissing) {
			t.Fatalf("worktrees err = %v", err)
		}
	}
}

func TestRepositoryDetectionWithoutGit(t *testing.T) {
	plain := t.TempDir()
	if desktopgit.InWorkTree(plain) || desktopgit.IsBareRepository(plain) {
		t.Fatal("plain directory detected as repository")
	}
	linked := t.TempDir()
	if err := os.WriteFile(filepath.Join(linked, ".git"), []byte("gitdir: /elsewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !desktopgit.InWorkTree(linked) {
		t.Fatal("linked worktree not detected")
	}
	bare := t.TempDir()
	for _, name := range []string{"objects", "refs"} {
		if err := os.Mkdir(filepath.Join(bare, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bare, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !desktopgit.IsBareRepository(bare) {
		t.Fatal("bare repository not detected")
	}
}

func TestGitMissingReadErrorUsesSpecificStatus(t *testing.T) {
	recorder := httptest.NewRecorder()
	server.WriteGitReadErrorForTest(recorder, desktopgit.ErrGitMissing)
	var body map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusFailedDependency || body["code"] != "git_missing" {
		t.Fatalf("code = %d, body = %v", recorder.Code, body)
	}
	recorder = httptest.NewRecorder()
	server.WriteGitReadErrorForTest(recorder, errors.New("boom"))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d", recorder.Code)
	}
}

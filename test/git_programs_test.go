package test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/gitrun"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

type programRepository struct {
	t                   *testing.T
	root, outside, home string
}

func newProgramRepository(t *testing.T) programRepository {
	t.Helper()
	if !isolation.InternalAvailable() {
		t.Skip("requires the internal sandbox")
	}
	clearGitIdentityEnvironment(t)
	setSolomonHome(t, t.TempDir())
	repo := programRepository{t, t.TempDir(), t.TempDir(), t.TempDir()}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(repo.home, "gitconfig"))
	repo.write(filepath.Join(repo.home, "gitconfig"), "[user]\n\tname = Global\n\temail = global@example.com\n")
	repo.git("init", "-q", "-b", "main")
	repo.write("file.txt", "first")
	repo.write("filtered.data", "first")
	repo.write(".gitattributes", "*.data filter=test\n")
	repo.git("add", ".")
	repo.git("commit", "-qm", "initial")
	return repo
}

func (r programRepository) path(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(r.root, name)
}

func (r programRepository) write(name, content string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(r.path(name)), 0700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(r.path(name), []byte(content), 0700); err != nil {
		r.t.Fatal(err)
	}
}

func (r programRepository) git(args ...string) string {
	r.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", r.root}, args...)...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r programRepository) program(name, body string) string {
	r.t.Helper()
	marker := filepath.ToSlash(filepath.Join(r.outside, "escaped"))
	r.write(name, "#!/bin/sh\necho ran 2>/dev/null >> '"+marker+"'\n"+body+"\n")
	return filepath.ToSlash(r.path(name))
}

func (r programRepository) contained(action string) {
	r.t.Helper()
	if _, err := os.Stat(filepath.Join(r.outside, "escaped")); err == nil {
		r.t.Fatalf("%s ran a repository program outside the sandbox", action)
	}
}

func (r programRepository) exists(name string) bool {
	_, err := os.Stat(r.path(name))
	return err == nil
}

func TestGitReadsNeverRunRepositoryPrograms(t *testing.T) {
	repo := newProgramRepository(t)
	repo.git("config", "core.fsmonitor", repo.program(".git/monitor", "exit 1"))
	repo.git("config", "filter.test.clean", "sh '"+repo.program(".git/filter", "cat")+"'")
	repo.git("config", "diff.external", repo.program(".git/external", ""))
	repo.git("config", "log.showSignature", "true")
	repo.git("config", "gpg.program", repo.program(".git/gpg", ""))
	repo.program(".git/hooks/post-index-change", "")
	_ = os.Remove(filepath.Join(repo.outside, "escaped"))
	repo.write("file.txt", "second")
	repo.write("filtered.data", "second")
	repo.write("new.txt", "new")

	status, err := server.GitStatusForTest(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	if status.Changes["file.txt"] != "M" || status.Changes["filtered.data"] != "M" || status.Changes["new.txt"] != "U" {
		t.Errorf("changes: %v", status.Changes)
	}
	repo.contained("status")
	if _, err := server.GitHistoryForTest(repo.root); err != nil {
		t.Error(err)
	}
	if _, err := server.GitBranchesForTest(repo.root); err != nil {
		t.Error(err)
	}
	snapshot, err := filechanges.Capture(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Close()
	repo.contained("history, branches or tracking")
}

func TestCommitRunsHooksInsideTheSandbox(t *testing.T) {
	repo := newProgramRepository(t)
	repo.program(".git/hooks/pre-commit", "echo hook > hook-ran")
	repo.write("sub/dir/file.txt", "nested")
	repo.git("add", "sub")
	_ = os.Remove(filepath.Join(repo.outside, "escaped"))
	err := gitrun.Commit(context.Background(), filepath.Join(repo.root, "sub", "dir"), "nested project", "")
	repo.contained("commit")
	if runtime.GOOS == "windows" {
		if !errors.Is(err, gitrun.ErrHooksUnapproved) || repo.git("log", "-1", "--format=%s") != "initial" {
			t.Fatalf("commit with a hook: %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if !repo.exists("hook-ran") {
		t.Error("the hook did not run")
	}
	if got := repo.git("log", "-1", "--format=%s|%an <%ae>"); got != "nested project|Global <global@example.com>" {
		t.Errorf("commit: %s", got)
	}
}

func TestStagingKeepsRepositoryAndUserFilters(t *testing.T) {
	for _, scope := range []string{"--local", "--global"} {
		for _, hook := range []bool{false, true} {
			repo := newProgramRepository(t)
			repo.git("config", scope, "filter.test.clean", "tr a-z A-Z")
			if hook {
				repo.program(".git/hooks/post-index-change", "")
			}
			_ = os.Remove(filepath.Join(repo.outside, "escaped"))
			repo.write("filtered.data", "content")
			if err := gitrun.Write(context.Background(), repo.root, "add", "--", "filtered.data"); err != nil {
				if runtime.GOOS == "windows" && (hook || scope == "--local") && errors.Is(err, gitrun.ErrRepositoryPrograms) {
					continue
				}
				t.Fatal(err)
			}
			repo.contained("staging")
			if got := repo.git("show", ":filtered.data"); got != "CONTENT" {
				t.Errorf("%s, hook %v: staged %q", scope, hook, got)
			}
		}
	}
}

func TestLinkedWorktreeRunsHooksInsideTheSandbox(t *testing.T) {
	repo, projectID := worktreeFixture(t)
	linked := repo.worktree(projectID, "linked")
	commit := func(name string) error {
		repo.write(filepath.Join(linked, name), name)
		repo.git("-C", linked, "add", name)
		return gitrun.Commit(context.Background(), linked, name, "")
	}
	if err := commit("plain"); err != nil {
		t.Fatal(err)
	}
	repo.program(".git/hooks/pre-commit", "echo hook > hook-ran")
	err := commit("hooked")
	repo.contained("linked worktree commit")
	if runtime.GOOS == "windows" {
		if !errors.Is(err, gitrun.ErrHooksUnapproved) {
			t.Errorf("commit with a hook: %v", err)
		}
		return
	}
	if err != nil || !repo.exists(filepath.Join(linked, "hook-ran")) {
		t.Errorf("commit with a hook: %v", err)
	}
	if hooks, err := gitrun.CommitHooks(context.Background(), linked); hooks != nil || err != nil {
		t.Errorf("hooks to review: %v, %v", hooks, err)
	}
}

func TestReviewedHooksRunOutsideTheSandbox(t *testing.T) {
	repo := newProgramRepository(t)
	if hooks, err := gitrun.CommitHooks(context.Background(), repo.root); hooks != nil || err != nil {
		t.Fatalf("hooks without any: %v, %v", hooks, err)
	}
	directory := t.TempDir()
	repo.git("config", "core.hooksPath", filepath.ToSlash(directory))
	before := repo.program(filepath.Join(directory, "pre-commit"), "exit 0")
	repo.program(filepath.Join(directory, "post-commit"), "exit 0")
	repo.write("new", "new")
	repo.git("add", "new")
	if err := gitrun.Commit(context.Background(), repo.root, "unapproved", ""); !errors.Is(err, gitrun.ErrHooksUnapproved) {
		t.Fatalf("commit without review: %v", err)
	}
	hooks, err := gitrun.CommitHooks(context.Background(), repo.root)
	if err != nil || hooks == nil || len(hooks.Hooks) != 2 || hooks.Hooks[0].Name != "pre-commit" || hooks.Hooks[1].Name != "post-commit" || hooks.Hooks[0].Project || !strings.Contains(hooks.Hooks[0].Content, "exit 0") {
		t.Fatalf("hooks: %+v, %v", hooks, err)
	}
	repo.write(before, "#!/bin/sh\nexit 0\n")
	if err := gitrun.Commit(context.Background(), repo.root, "changed", hooks.Digest); !errors.Is(err, gitrun.ErrHooksChanged) {
		t.Fatalf("commit after the hook changed: %v", err)
	}
	repo.contained("commit after the hook changed")
	if hooks, err = gitrun.CommitHooks(context.Background(), repo.root); err != nil {
		t.Fatal(err)
	}
	repo.git("config", "filter.test.clean", "cat")
	if err := gitrun.Commit(context.Background(), repo.root, "filtered", hooks.Digest); !errors.Is(err, gitrun.ErrRepositoryPrograms) {
		t.Errorf("commit with a filter: %v", err)
	}
	repo.git("config", "--unset", "filter.test.clean")
	if err := gitrun.Commit(context.Background(), repo.root, "approved", hooks.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo.outside, "escaped")); err != nil {
		t.Error("the approved hook did not run")
	}
	if got := repo.git("log", "-1", "--format=%s"); got != "approved" {
		t.Errorf("commit: %s", got)
	}
}

func TestReviewedHooksShowHuskyScripts(t *testing.T) {
	repo := newProgramRepository(t)
	directory := filepath.Join(t.TempDir(), ".husky")
	for _, name := range []string{"pre-commit", "commit-msg", "post-commit"} {
		repo.write(filepath.Join(directory, "_", name), "#!/usr/bin/env sh\n. \"$(dirname \"$0\")/h\"\n")
	}
	repo.write(filepath.Join(directory, "_", "h"), "exit 0\n")
	repo.write(filepath.Join(directory, "pre-commit"), "npm test\n")
	repo.git("config", "core.hooksPath", filepath.ToSlash(filepath.Join(directory, "_")))
	hooks, err := gitrun.CommitHooks(context.Background(), repo.root)
	if err != nil || hooks == nil {
		t.Fatalf("%v, %v", hooks, err)
	}
	var shown []string
	for _, hook := range hooks.Hooks {
		shown = append(shown, hook.Name+" "+filepath.Base(hook.Path))
	}
	if strings.Join(shown, "|") != "pre-commit pre-commit|husky h" {
		t.Errorf("hooks: %v", shown)
	}
}

func TestCommitSigningStaysOutsideTheSandbox(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("requires ssh-keygen")
	}
	repo := newProgramRepository(t)
	key := filepath.Join(repo.home, "key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	repo.git("config", "--global", "gpg.format", "ssh")
	repo.git("config", "--global", "user.signingKey", key)
	repo.git("config", "--global", "commit.gpgSign", "true")
	repo.git("config", "gpg.ssh.program", repo.program(".git/signer", "exit 1"))
	if runtime.GOOS != "windows" {
		repo.program(".git/hooks/pre-commit", "exit 0")
	}
	_ = os.Remove(filepath.Join(repo.outside, "escaped"))
	parent := repo.git("rev-parse", "HEAD")
	repo.write("file.txt", "signed")
	repo.git("add", "file.txt")
	const message = "signed\n\nBody è"
	if err := gitrun.Commit(context.Background(), repo.root, message, ""); err != nil {
		t.Fatal(err)
	}
	repo.contained("signing")
	raw := repo.git("cat-file", "commit", "HEAD")
	if !strings.Contains(raw, "gpgsig -----BEGIN SSH SIGNATURE-----") || !strings.HasSuffix(raw, message) || !strings.Contains(raw, "author Global <global@example.com>") {
		t.Errorf("commit: %s", raw)
	}
	if repo.git("rev-parse", "HEAD^") != parent || repo.git("diff", "--cached", "--name-only") != "" {
		t.Error("history or index changed")
	}

	head := repo.git("rev-parse", "HEAD")
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(key + ".pub")
	repo.write("file.txt", "unsigned")
	repo.git("add", "file.txt")
	if err := gitrun.Commit(context.Background(), repo.root, "unsigned", ""); err == nil {
		t.Error("a commit that could not be signed succeeded")
	}
	if repo.git("rev-parse", "HEAD") != head || repo.git("diff", "--cached", "--name-only") != "file.txt" {
		t.Error("the failed signature left a commit or lost the staged file")
	}
}

func TestStagingFailsWhenAFilterCannotRun(t *testing.T) {
	repo := newProgramRepository(t)
	repo.git("config", "filter.test.clean", "solomon-missing-filter")
	repo.write("filtered.data", "secret")
	if err := gitrun.Write(context.Background(), repo.root, "add", "--", "filtered.data"); err == nil {
		t.Error("staged a file without its filter")
	}
	if got := repo.git("show", ":filtered.data"); got != "first" {
		t.Errorf("staged %q", got)
	}
}

func TestStandardLFSHooksDoNotBlockGitActions(t *testing.T) {
	repo := newProgramRepository(t)
	linked := filepath.Join(t.TempDir(), "linked")
	repo.git("worktree", "add", "-q", linked)
	for _, name := range []string{"post-checkout", "post-commit"} {
		repo.write(".git/hooks/"+name, "#!/bin/sh\ncommand -v git-lfs >/dev/null 2>&1 || { echo >&2 \"missing\"; exit 2; }\ngit lfs "+name+" \"$@\"\n")
	}
	repo.write(filepath.Join(linked, "new"), "new")
	if err := gitrun.Write(context.Background(), linked, "add", "--", "new"); err != nil {
		t.Fatal(err)
	}
	if err := gitrun.Commit(context.Background(), linked, "new", ""); err != nil {
		t.Fatal(err)
	}
	if err := gitrun.Write(context.Background(), linked, "checkout", "-b", "other"); err != nil {
		t.Fatal(err)
	}
}

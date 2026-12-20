package windows_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func TestWindowsFilesNoneAndAttachments(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	private := t.TempDir()
	t.Setenv("SOLOMON_HOME", private)
	attached := filepath.Join(private, "attachment.txt")
	neighbor := filepath.Join(private, "neighbor.txt")
	workspace := filepath.Join(root, "workspace.txt")
	for _, path := range []string{attached, neighbor, workspace} {
		if err := os.WriteFile(path, []byte("scoped-content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{attached, neighbor, workspace} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "none", Allowed: []string{attached}})
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", path)
			cmd.Dir = root
			close, err := isolation.Prepare(ctx, cmd, false)
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			out, err := isolation.CombinedOutput(cmd)
			if path == attached {
				if err != nil || !strings.Contains(string(out), "scoped-content") {
					t.Fatalf("attachment inaccessible: %v %s", err, out)
				}
			} else if err == nil || strings.Contains(string(out), "scoped-content") {
				t.Fatalf("unapproved file accessible: %v %s", err, out)
			}
		})
	}
}

func TestWindowsWorkspaceLeavesUnrelatedPrivateACLUnchanged(t *testing.T) {
	// Separate temporary directories: t.TempDir would give both the same new
	// parent, which receives the sandbox's ancestor traverse entry. Some
	// security tools react to that change by restamping sibling ACLs.
	root, private := separateTempDir(t), separateTempDir(t)
	t.Setenv("SOLOMON_HOME", private)
	target := filepath.Join(private, "private.txt")
	if err := os.WriteFile(target, []byte("private fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	acl := func() string {
		t.Helper()
		out, err := exec.Command("icacls.exe", private).CombinedOutput()
		if err != nil {
			t.Fatalf("read private ACL: %v: %s", err, out)
		}
		return string(out)
	}
	before := acl()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	ctx = usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Backend: "internal", Root: root, Files: "workspace"})
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", target)
	cmd.Dir = root
	close, err := isolation.Prepare(ctx, cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	if during := acl(); during != before {
		t.Fatalf("sandbox rewrote ACL outside its file grants:\nbefore: %s\nduring: %s", before, during)
	}
	if out, err := isolation.CombinedOutput(cmd); err == nil || strings.Contains(string(out), "private fixture") {
		t.Fatalf("unrelated private file was readable: %v %s", err, out)
	}
}

func TestWindowsUserScopeSkipsPrivateTreeOnRepeatedCommands(t *testing.T) {
	profile, workspace := t.TempDir(), t.TempDir()
	private := filepath.Join(profile, ".solomon")
	t.Setenv("USERPROFILE", profile)
	t.Setenv("SOLOMON_HOME", private)
	cache := filepath.Join(private, "cache")
	if err := os.MkdirAll(cache, 0700); err != nil {
		t.Fatal(err)
	}
	for i := range 1200 {
		if err := os.WriteFile(filepath.Join(cache, fmt.Sprintf("fixture-%04d.txt", i)), []byte("private fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	allowed := filepath.Join(profile, "allowed.txt")
	if err := os.WriteFile(allowed, []byte("readable fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(cache, "fixture-0000.txt")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	acl := func() string {
		t.Helper()
		out, err := exec.Command("icacls.exe", target).CombinedOutput()
		if err != nil {
			t.Fatalf("read fixture ACL: %v: %s", err, out)
		}
		return string(out)
	}
	var privateACL string
	for i, path := range []string{allowed, target, allowed, target} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		policy := usage.Policy{Level: "ask-execution", Backend: "internal", Root: workspace, Files: "user"}
		attached := i == 3
		if attached {
			policy.Allowed = []string{target}
		}
		ctx = usage.WithPolicy(ctx, policy)
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", path)
		cmd.Dir = workspace
		start := time.Now()
		close, err := isolation.Prepare(ctx, cmd, false)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		t.Logf("command %d preparation: %s", i+1, time.Since(start))
		currentACL := acl()
		out, err := isolation.CombinedOutput(cmd)
		close()
		cancel()
		if i == 0 {
			privateACL = currentACL
		} else if !attached && currentACL != privateACL {
			t.Fatal("later AppContainer preparation changed a private descendant's ACL")
		}
		if after := acl(); after != privateACL {
			t.Fatal("AppContainer cleanup changed a private descendant's ACL")
		}
		if attached {
			if err != nil || !strings.Contains(string(out), "private fixture") {
				t.Fatalf("approved attachment was inaccessible: %v: %s", err, out)
			}
		} else if path == target {
			if err == nil || !strings.Contains(string(out), "Access is denied") {
				t.Fatalf("private read returned %v: %s", err, out)
			}
		} else if err != nil || !strings.Contains(string(out), "readable fixture") {
			t.Fatalf("authorized profile read returned %v: %s", err, out)
		}
	}
}

func TestWindowsShellGrantsOnlyRequestedUserPaths(t *testing.T) {
	profile, workspace, outside := t.TempDir(), t.TempDir(), t.TempDir()
	private := filepath.Join(profile, ".solomon")
	t.Setenv("USERPROFILE", profile)
	t.Setenv("SOLOMON_HOME", private)
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(profile, "input.txt")
	neighbor := filepath.Join(profile, "neighbor.txt")
	external := filepath.Join(outside, "external.txt")
	protected := filepath.Join(private, "protected.txt")
	workspaceFile := filepath.Join(workspace, "workspace-explicit.txt")
	for _, path := range []string{input, neighbor, external, protected, workspaceFile} {
		if err := os.WriteFile(path, []byte("fixture content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("icacls.exe", workspaceFile, "/inheritance:d").CombinedOutput(); err != nil {
		t.Fatalf("protect fixture from inheriting new ACL entries: %v: %s", err, out)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, level, target string
		requested           []string
		read, reject        bool
	}{
		{"undeclared-path", "user", input, nil, false, false},
		{"requested-path", "user", input, []string{input}, true, false},
		{"neighbor", "user", neighbor, []string{input}, false, false},
		{"outside-policy", "user", external, []string{external}, false, true},
		{"outside-workspace", "workspace", input, []string{input}, false, true},
		{"protected", "system", protected, []string{protected}, false, true},
		{"protected-inheritance", "workspace", workspaceFile, nil, false, false},
		{"explicit-in-workspace", "workspace", workspaceFile, []string{workspaceFile}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			level := "ask-execution"
			if len(tc.requested) > 0 {
				level = "full"
			}
			ctx = usage.WithPolicy(ctx, usage.Policy{Level: level, Backend: "internal", Root: workspace, Files: tc.level})
			cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", tc.target)
			cmd.Dir = workspace
			close, err := isolation.PrepareShell(ctx, cmd, false, tc.requested)
			if tc.reject {
				if err == nil {
					close()
					t.Fatal("request should be rejected before starting a process")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer close()
			out, err := isolation.CombinedOutput(cmd)
			if read := err == nil && strings.Contains(string(out), "fixture content"); read != tc.read {
				t.Fatalf("read allowed = %v, want %v: %v: %s", read, tc.read, err, out)
			}
		})
	}
}

func TestWindowsShellBatchReusesWorkspaceGrant(t *testing.T) {
	profile, workspace := t.TempDir(), t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("SOLOMON_HOME", t.TempDir())
	extra := filepath.Join(profile, "extra.txt")
	if err := os.WriteFile(extra, []byte("batch fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	acl := func() string {
		t.Helper()
		out, err := exec.Command("icacls.exe", workspace).CombinedOutput()
		if err != nil {
			t.Fatalf("read workspace ACL: %v: %s", err, out)
		}
		return string(out)
	}
	before := acl()
	ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: "ask-execution", Backend: "internal", Root: workspace, Files: "user"})
	ctx, closeBatch := isolation.BeginShellBatch(ctx)
	t.Cleanup(closeBatch)
	var sharedACL string
	for i := range 4 {
		commandCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		args := []string{"-test.run=^TestWindowsProcessChild$", "--", "--read-file-child", extra}
		if i == 1 {
			args = []string{"-test.run=^TestWindowsProcessChild$", "--", "--sleep-child"}
		}
		cmd := exec.CommandContext(commandCtx, executable, args...)
		cmd.Dir = workspace
		var requested []string
		if i == 0 {
			requested = []string{extra}
		}
		closeCommand, err := isolation.PrepareShell(commandCtx, cmd, false, requested)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		current := acl()
		var out []byte
		if i == 1 {
			if err := isolation.Start(cmd); err != nil {
				closeCommand()
				cancel()
				t.Fatal(err)
			}
			cancel()
			err = cmd.Wait()
		} else {
			out, err = isolation.CombinedOutput(cmd)
		}
		closeCommand()
		cancel()
		if i == 0 {
			sharedACL = current
			if sharedACL == before || err != nil || string(out) != "batch fixture" {
				t.Fatalf("first command failed to use its grants: %v: %s", err, out)
			}
		} else if i == 1 {
			if err == nil {
				t.Fatal("canceled command completed successfully")
			}
		} else if err == nil || !strings.Contains(string(out), "Access is denied") {
			t.Fatalf("command %d reused the first command's extra path: %v: %s", i+1, err, out)
		}
		if current != sharedACL || acl() != sharedACL {
			t.Fatalf("command %d changed the batch workspace ACL", i+1)
		}
	}
	closeBatch()
	// The workspace grant is persistent and belongs to a capability derived
	// from the workspace, not to the batch's AppContainer, so the next batch
	// reuses it without rewriting the ACL of the whole tree.
	released := acl()
	if strings.Contains(released, "S-1-15-2-") || !strings.Contains(sharedACL, "S-1-15-3-1024-") || released != sharedACL {
		t.Fatalf("batch did not keep only its persistent workspace grant\nbefore:\n%s\nduring:\n%s\nafter:\n%s", before, sharedACL, released)
	}
	ctx, closeNext := isolation.BeginShellBatch(usage.WithPolicy(context.Background(), usage.Policy{Level: "ask-execution", Backend: "internal", Root: workspace, Files: "workspace"}))
	defer closeNext()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestWindowsProcessChild$", "--", "--sleep-child")
	cmd.Dir = workspace
	closeCommand, err := isolation.PrepareShell(ctx, cmd, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	closeCommand()
	if again := acl(); again != sharedACL {
		t.Fatalf("a later batch changed the workspace ACL\nbefore:\n%s\nafter:\n%s", sharedACL, again)
	}
}

func separateTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "solomon-scope-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

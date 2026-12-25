package isolation

import (
	"context"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func internal(ctx context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) (func(), error) {
	roots, err := allowedRoots(policy)
	if err != nil {
		return nil, err
	}
	home := "/tmp"
	if real := sandboxHome(policy); real != "" {
		home = real
	}
	args := []string{"--die-with-parent", "--new-session", "--unshare-all", "--cap-drop", "ALL", "--tmpfs", "/"}
	environment := map[string]string{"PATH": linuxSandboxPath(roots, policy.Backend), "HOME": home}
	if webbridge.DirectApproved(ctx) {
		args = append(args, "--share-net")
	}
	system := false
	for _, root := range roots {
		if root == "/" {
			system = true
		}
	}
	if system {
		args = append(args, "--bind", "/", "/")
	} else {
		for _, path := range linuxSystemRoots {
			if _, err := os.Stat(path); err == nil {
				args = append(args, "--ro-bind", path, path)
			}
		}
	}
	args = append(args, "--tmpfs", "/tmp", "--tmpfs", "/run", "--proc", "/proc", "--dev", "/dev")
	if system && policy.Root != "/" {
		args = append(args, "--bind", policy.Root, policy.Root)
		for _, root := range roots {
			if root != "/" {
				args = append(args, "--bind", root, root)
			}
		}
	}
	if !system {
		for _, root := range roots {
			args = append(args, "--bind", root, root)
		}
	}
	for _, root := range hiddenRoots() {
		if info, err := os.Stat(root); err == nil {
			if info.IsDir() {
				args = append(args, "--tmpfs", root)
			} else {
				args = append(args, "--ro-bind", "/dev/null", root)
			}
		}
	}
	if root := solomonWorktree(policy.Root); root != "" && policy.Files != "none" {
		args = append(args, "--bind", root, root)
	}
	attachments, err := attachmentPaths(policy.Allowed)
	if err != nil {
		return nil, err
	}
	for _, path := range attachments {
		args = append(args, "--bind", path, path)
	}

	if socket != "" {
		args = append(args, "--ro-bind", filepath.Dir(socket), filepath.Dir(socket))
		environment["SOLOMON_WEB_SOCKET"] = socket
	}
	ports := ""
	if !webbridge.DirectApproved(ctx) {
		var dirs []string
		if ports, dirs, err = portrelay.From(ctx).Isolate(); err != nil {
			return nil, err
		}
		for _, dir := range dirs {
			args = append(args, "--ro-bind", dir, dir)
		}
		if ports != "" {
			environment[portrelay.Env] = ports
		}
	}
	if executable, err := childproc.Executable(); err == nil {
		args = append(args, "--ro-bind", executable, "/tmp/solomon-tools/solomon")
	}
	if _, err := os.Stat(cmd.Dir); err == nil {
		args = append(args, "--dir", cmd.Dir)
	}
	for key, value := range policy.Environment {
		environment[key] = value
	}
	cmd.Env = []string{}
	for key, value := range environment {
		if strings.HasPrefix(key, "LD_") || key == "GLIBC_TUNABLES" {
			args = append(args, "--setenv", key, value)
			continue
		}
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	args = append(args, "--chdir", cmd.Dir, "--")
	if socket != "" || ports != "" {
		args = append(args, "/tmp/solomon-tools/solomon", "web-proxy-child")
	}
	args = append(args, cmd.Path)
	args = append(args, cmd.Args[1:]...)
	return nil, replace(cmd, "bwrap", args)
}

func windowsAvailable() bool { return false }

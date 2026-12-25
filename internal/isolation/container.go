package isolation

import (
	"context"
	"crypto/rand"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func container(ctx context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) error {
	roots, err := allowedRoots(policy)
	if err != nil {
		return err
	}
	if err := ensureImage(ctx, policy.Backend); err != nil {
		return err
	}
	name := "solomon-sandbox-" + rand.Text()
	network := "--network=none"
	if webbridge.DirectApproved(ctx) {
		network = "--network=bridge"
	}
	args := []string{"run", "--rm", "--interactive", "--pull=never", "--name", name, network, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=4096", "--tmpfs", "/tmp:rw,nosuid,nodev", "--tmpfs", "/run:rw,nosuid,nodev", "--workdir", cmd.Dir, "--env", "HOME=" + containerHome(policy), "--env", "PATH=" + linuxSandboxPath(roots, policy.Backend)}
	if runtime.GOOS != "windows" {
		if policy.Backend == "podman" {
			args = append(args, "--userns=keep-id")
		}
		args = append(args, "--user", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()))
	}
	bind := func(source, target string, readOnly bool) error {
		if strings.ContainsAny(source+target, ",\n\r") {
			return fmt.Errorf("sandbox mount path contains unsupported characters")
		}
		mount := "type=bind,src=" + source + ",dst=" + target
		if readOnly {
			mount += ",readonly"
		}
		args = append(args, "--mount", mount)
		return nil
	}
	if runtime.GOOS == "linux" {
		for _, path := range linuxSystemRoots {
			if _, err := os.Stat(path); err == nil {
				if err := bind(path, path, true); err != nil {
					return err
				}
			}
		}
	}
	if policy.Files == "system" && policy.Root != "/" {
		roots = append(roots, policy.Root)
	}
	for _, root := range roots {
		if root == string(filepath.Separator) {
			if runtime.GOOS != "linux" {
				return fmt.Errorf("System Files access is unavailable through this container host")
			}
			entries, err := os.ReadDir("/")
			if err != nil {
				return err
			}
			for _, entry := range entries {
				path := "/" + entry.Name()
				switch path {
				case "/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc", "/dev", "/proc", "/sys", "/run", "/tmp":
					continue
				}
				info, err := os.Lstat(path)
				if err != nil || info.Mode()&os.ModeSymlink != 0 {
					continue
				}
				if err := bind(path, path, false); err != nil {
					return err
				}
			}
		} else if err := bind(root, root, false); err != nil {
			return err
		}
	}
	args = append(args, "--tmpfs", "/var/run:rw,nosuid,nodev", "--tmpfs", "/var/tmp:rw,nosuid,nodev")

	for _, root := range hiddenRoots() {
		if info, err := os.Stat(root); err == nil {
			if info.IsDir() {
				args = append(args, "--tmpfs", root+":ro,nosuid,nodev")
			} else {
				if err := bind("/dev/null", root, true); err != nil {
					return err
				}
			}
		}
	}
	attachments, err := attachmentPaths(policy.Allowed)
	if err != nil {
		return err
	}
	for _, path := range attachments {
		if err := bind(path, path, false); err != nil {
			return err
		}
	}

	if socket != "" {
		if err := bind(filepath.Dir(socket), filepath.Dir(socket), true); err != nil {
			return err
		}
		args = append(args, "--env", "SOLOMON_WEB_SOCKET="+socket)
	}
	ports := ""
	if access := portrelay.From(ctx); runtime.GOOS == "linux" {
		var dirs []string
		if ports, dirs, err = access.Isolate(); err != nil {
			return err
		}
		for _, dir := range dirs {
			if err := bind(dir, dir, true); err != nil {
				return err
			}
		}
		if ports != "" {
			args = append(args, "--env", portrelay.Env+"="+ports)
		}
	} else if access.Server != nil {
		return fmt.Errorf("commands in a %s sandbox cannot open ports on this system; select the Internal sandbox", policy.Backend)
	}
	if runtime.GOOS == "linux" {
		if executable, err := childproc.Executable(); err == nil {
			if err := bind(executable, "/tmp/solomon-tools/solomon", true); err != nil {
				return err
			}
		}
	}
	for key := range policy.Environment {
		args = append(args, "--env", key)
	}
	if (socket != "" || ports != "") && runtime.GOOS == "linux" {
		args = append(args, "--entrypoint", "/tmp/solomon-tools/solomon", containerImage, "web-proxy-child", cmd.Path)
	} else {
		args = append(args, "--entrypoint", cmd.Path, containerImage)
	}
	args = append(args, cmd.Args[1:]...)
	cmd.Env = os.Environ()
	for key, value := range policy.Environment {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	if err := replace(cmd, policy.Backend, args); err != nil {
		return err
	}
	cmd.Cancel = func() error {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return childproc.CommandContext(cleanup, policy.Backend, "rm", "--force", name).Run()
	}
	cmd.WaitDelay = 5 * time.Second
	return nil
}

func containerHome(policy usage.Policy) string {
	if home := sandboxHome(policy); home != "" {
		return home
	}
	return "/tmp"
}

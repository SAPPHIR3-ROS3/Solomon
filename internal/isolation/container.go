package isolation

import (
	"context"
	"crypto/rand"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const containerImage = "alpine:3.21"

func container(ctx context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) error {
	roots, err := allowedRoots(policy)
	if err != nil {
		return err
	}
	if _, err := exec.CommandContext(ctx, policy.Backend, "image", "inspect", containerImage).Output(); err != nil {
		return fmt.Errorf("%s requires the local sandbox image %s; install it explicitly before using this backend", policy.Backend, containerImage)
	}
	name := "solomon-sandbox-" + rand.Text()
	args := []string{"run", "--rm", "--interactive", "--pull=never", "--name", name, "--network=none", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=4096", "--tmpfs", "/tmp:rw,nosuid,nodev", "--tmpfs", "/run:rw,nosuid,nodev", "--workdir", cmd.Dir, "--env", "HOME=/tmp", "--env", "PATH=/tmp/solomon-tools:/usr/local/bin:/usr/bin:/bin"}
	if runtime.GOOS != "windows" {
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
		for _, path := range []string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc"} {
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
	if runtime.GOOS == "linux" {
		if executable, err := os.Executable(); err == nil {
			if err := bind(executable, "/tmp/solomon-tools/solomon", true); err != nil {
				return err
			}
		}
	}
	for key := range policy.Environment {
		args = append(args, "--env", key)
	}
	args = append(args, "--entrypoint", cmd.Path, containerImage)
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
		return exec.CommandContext(cleanup, policy.Backend, "rm", "--force", name).Run()
	}
	cmd.WaitDelay = 5 * time.Second
	return nil
}

package isolation

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

func internal(ctx context.Context, cmd *exec.Cmd, policy usage.Policy, socket string) (func(), error) {
	roots, err := allowedRoots(policy)
	if err != nil {
		return nil, err
	}
	scratch, err := os.MkdirTemp("", "solomon-sandbox-*")
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(scratch)
	if err != nil {
		_ = os.RemoveAll(scratch)
		return nil, err
	}
	scratch = resolved
	cleanup := func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = os.RemoveAll(scratch)
	}
	profile := `(version 1)(deny default)(allow process-exec process-fork sysctl-read mach-lookup)(allow process-info* signal (target same-sandbox))(allow file-read-metadata)(allow file-read* (literal "/") (subpath "/usr") (subpath "/System") (subpath "/Library") (subpath "/bin") (subpath "/sbin") (subpath "/private/etc") (subpath "/usr/local") (subpath "/opt/homebrew") (subpath "/opt/local"))(allow file-read* file-write* (literal "/dev/null") (literal "/dev/zero") (literal "/dev/stdin") (literal "/dev/stdout") (literal "/dev/stderr") (subpath "/dev/fd"))(allow file-read* (literal "/dev/random") (literal "/dev/urandom"))`
	// Without these services mktemp and here-documents use TMPDIR, not the
	// temporary directory that every application of the user shares. Either one
	// alone is enough for them to find that directory, so both are denied.
	profile += `(deny mach-lookup (global-name "com.apple.bsd.dirhelper") (global-name "com.apple.system.opendirectoryd.membership"))`
	profile += fmt.Sprintf("(allow file-read* file-write* (subpath %s))(allow file-read* (literal %s))", strconv.Quote(scratch), strconv.Quote(cmd.Path))
	home := scratch
	if real := sandboxHome(policy); real != "" {
		home = real
	}
	cmd.Env = []string{"PATH=" + sandboxPath([]string{"/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}, roots, policy.Backend), "HOME=" + home, "TMPDIR=" + scratch, "TMPPREFIX=" + filepath.Join(scratch, "zsh")}
	for _, root := range roots {
		profile += fmt.Sprintf("(allow file-read* file-write* (subpath %s))", strconv.Quote(root))
	}
	attachments, err := attachmentPaths(policy.Allowed)
	if err != nil {
		cleanup()
		return nil, err
	}
	for _, root := range hiddenRoots() {
		root, err = filepath.EvalSymlinks(root)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			cleanup()
			return nil, err
		}
		match := fmt.Sprintf("(require-all (subpath %s)", strconv.Quote(root))
		for _, path := range attachments {
			match += fmt.Sprintf(" (require-not (literal %s))", strconv.Quote(path))
		}
		profile += "(deny file-read* file-write* " + match + "))"
	}
	if root := solomonWorktree(policy.Root); root != "" && policy.Files != "none" {
		profile += fmt.Sprintf("(allow file-read* file-write* (subpath %s))", strconv.Quote(root))
		for parent := filepath.Dir(root); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			profile += fmt.Sprintf("(allow file-read-metadata (literal %s))", strconv.Quote(parent))
		}
	}
	for _, path := range attachments {
		profile += fmt.Sprintf("(allow file-read* file-write* (literal %s))", strconv.Quote(path))
	}

	if socket != "" {
		socket, err = filepath.EvalSymlinks(socket)
		if err != nil {
			cleanup()
			return nil, err
		}
		cmd.Env = append(cmd.Env, "SOLOMON_WEB_SOCKET="+socket)
		profile += fmt.Sprintf("(allow network-outbound (remote unix-socket (path-literal %s)))", strconv.Quote(socket))
		profile += fmt.Sprintf("(allow network-outbound (remote unix-socket (path-literal %s)))(allow file-read* (subpath %s))",
			strconv.Quote(webbridge.ProxySocketPath(socket)), strconv.Quote(filepath.Dir(socket)))
		for _, key := range []string{webbridge.DarwinProxyEnv, tunnel.ProxyEnv, tunnel.UDPEnv} {
			addr := policy.Environment[key]
			if addr == "" {
				continue
			}
			_, port, err := net.SplitHostPort(addr)
			if err != nil {
				cleanup()
				return nil, err
			}
			profile += fmt.Sprintf("(allow network-outbound (remote ip \"localhost:%s\"))", port)
		}
		profile += `(allow network-bind (local ip "localhost:*"))(allow network-inbound (local ip "localhost:*"))`
		if executable, err := childproc.Executable(); err == nil {
			profile += fmt.Sprintf("(allow file-read* (literal %s))", strconv.Quote(executable))
		}
		if shims := policy.Environment[tunnel.ShimEnv]; shims != "" {
			cmd.Env[0] = "PATH=" + shims + string(os.PathListSeparator) + strings.TrimPrefix(cmd.Env[0], "PATH=")
		}
	}
	profile += webbridge.DarwinPorts(portrelay.From(ctx))
	if webbridge.DirectApproved(ctx) {
		// Direct network does not include solomonh, which starts daemons
		// outside the sandbox.
		profile += fmt.Sprintf("(allow network*)(deny network-outbound (remote unix-socket (path-literal %s)))", strconv.Quote(vault.SocketPath))
	}
	args := []string{"-p", profile, cmd.Path}
	args = append(args, cmd.Args[1:]...)
	if err := replace(cmd, "/usr/bin/sandbox-exec", args); err != nil {
		cleanup()
		return nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.WaitDelay = 3 * time.Second
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	for key, value := range policy.Environment {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return cleanup, nil
}

func windowsAvailable() bool { return false }

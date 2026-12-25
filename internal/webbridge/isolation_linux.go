package webbridge

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
)

var namespaceLoopback = func(mode namespace) bool {
	if mode == namespaceBrowser {
		return browserLoopback()
	}
	return shellLoopback()
}

var browserLoopback = sync.OnceValue(func() bool { return probeNamespaceLoopback(namespaceBrowser) })
var shellLoopback = sync.OnceValue(func() bool { return probeNamespaceLoopback(namespaceShell) })

func isolateNetwork(cmd *exec.Cmd, _ string, mode namespace, _ portrelay.Access) error {
	if !namespaceLoopback(mode) {
		return isolateWithBubblewrap(cmd)
	}
	return isolateWithNamespaces(cmd, mode)
}

func isolateWithBubblewrap(cmd *exec.Cmd) error {
	path, err := exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("network isolation requires Bubblewrap because this system blocks loopback setup in unprivileged user namespaces: %w", err)
	}
	cmd.Args = append([]string{path, "--die-with-parent", "--unshare-net", "--dev-bind", "/", "/", "--", cmd.Path}, cmd.Args[1:]...)
	cmd.Path = path
	return nil
}

func probeNamespaceLoopback(mode namespace) bool {
	target, err := exec.LookPath("true")
	if err != nil {
		return true
	}
	probe := exec.Command(target)
	if err := isolateWithNamespaces(probe, mode); err != nil {
		return false
	}
	return probe.Run() == nil
}

func SetNamespaceLoopbackForTest(allowed bool) func() {
	previous := namespaceLoopback
	namespaceLoopback = func(namespace) bool { return allowed }
	return func() { namespaceLoopback = previous }
}

func isolateWithNamespaces(cmd *exec.Cmd, mode namespace) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	attr := cmd.SysProcAttr
	attr.Cloneflags |= syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET
	// The child maps its own IDs (mapIdentity). os/exec would do it from this
	// process, which Linux refuses to the daemon solomonh starts: its memory
	// is closed, and until the child executes it is a copy of the daemon.
	attr.AmbientCaps = append(attr.AmbientCaps, unix.CAP_SYS_ADMIN, unix.CAP_NET_ADMIN, unix.CAP_SETPCAP)
	uid, gid := os.Geteuid(), os.Getegid()
	identity := fmt.Sprintf("%s%d %d 1:%d %d 1", identityArgument, uid, uid, gid, gid)
	if mode == namespaceBrowser {
		identity = fmt.Sprintf("%s0 %d 1:0 %d 1", identityArgument, uid, gid)
	}
	executable, err := childproc.Executable()
	if err != nil {
		return err
	}
	cmd.Args = append([]string{executable, "web-browser-child", identity, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = executable
	return nil
}

// identityArgument carries the lines of uid_map and gid_map.
const identityArgument = "--identity="

func mapIdentity(argument string) error {
	users, groups, ok := strings.Cut(strings.TrimPrefix(argument, identityArgument), ":")
	if !ok {
		return fmt.Errorf("invalid identity %q", argument)
	}
	for _, entry := range [][2]string{{"setgroups", "deny"}, {"gid_map", groups}, {"uid_map", users}} {
		if err := os.WriteFile("/proc/self/"+entry[0], []byte(entry[1]), 0); err != nil {
			return fmt.Errorf("map the user into the network namespace: %w", err)
		}
	}
	return nil
}

func RunBrowserChild(args []string) error {
	// Capabilities belong to the thread that executes the command.
	runtime.LockOSThread()
	if len(args) > 0 && strings.HasPrefix(args[0], identityArgument) {
		if err := mapIdentity(args[0]); err != nil {
			return err
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return fmt.Errorf("browser child command is missing")
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	loopback, err := unix.NewIfreq("lo")
	if err != nil {
		return err
	}
	if err := unix.IoctlIfreq(fd, unix.SIOCGIFFLAGS, loopback); err != nil {
		return err
	}
	loopback.SetUint16(loopback.Uint16() | unix.IFF_UP)
	if err := unix.IoctlIfreq(fd, unix.SIOCSIFFLAGS, loopback); err != nil {
		return fmt.Errorf("enable browser namespace loopback: %w", err)
	}
	if os.Getuid() != 0 {
		if err := clearAmbient(); err != nil {
			return err
		}
		return unix.Exec(args[0], args, os.Environ())
	}
	const secureNoRoot = 1
	const secureNoRootLocked = 2
	if err := unix.Prctl(unix.PR_SET_SECUREBITS, secureNoRoot|secureNoRootLocked, 0, 0, 0); err != nil {
		return err
	}
	if err := clearAmbient(); err != nil {
		return err
	}
	return unix.Exec(args[0], args, os.Environ())
}

func clearAmbient() error {
	return unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0)
}

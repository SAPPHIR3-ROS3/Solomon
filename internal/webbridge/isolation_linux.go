package webbridge

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

var namespaceLoopback = func(mode namespace) bool {
	if mode == namespaceBrowser {
		return browserLoopback()
	}
	return shellLoopback()
}

var browserLoopback = sync.OnceValue(func() bool { return probeNamespaceLoopback(namespaceBrowser) })
var shellLoopback = sync.OnceValue(func() bool { return probeNamespaceLoopback(namespaceShell) })

func isolateNetwork(cmd *exec.Cmd, _ string, mode namespace) error {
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
	attr.UidMappings = []syscall.SysProcIDMap{{ContainerID: os.Geteuid(), HostID: os.Geteuid(), Size: 1}}
	attr.GidMappings = []syscall.SysProcIDMap{{ContainerID: os.Getegid(), HostID: os.Getegid(), Size: 1}}
	attr.GidMappingsEnableSetgroups = false
	if mode == namespaceBrowser {
		attr.UidMappings[0].ContainerID = 0
		attr.GidMappings[0].ContainerID = 0
		attr.Credential = &syscall.Credential{NoSetGroups: true}
	} else {
		attr.AmbientCaps = append(attr.AmbientCaps, unix.CAP_NET_ADMIN)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	cmd.Args = append([]string{executable, "web-browser-child", cmd.Path}, cmd.Args[1:]...)
	cmd.Path = executable
	return nil
}

func RunBrowserChild(args []string) error {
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
		if err := unix.Prctl(unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0, 0, 0); err != nil {
			return err
		}
		return unix.Exec(args[0], args, os.Environ())
	}
	const secureNoRoot = 1
	const secureNoRootLocked = 2
	if err := unix.Prctl(unix.PR_SET_SECUREBITS, secureNoRoot|secureNoRootLocked, 0, 0, 0); err != nil {
		return err
	}
	return unix.Exec(args[0], args, os.Environ())
}

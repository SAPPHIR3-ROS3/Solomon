package webbridge

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

var namespaceLoopback = sync.OnceValue(probeNamespaceLoopback)

func isolateNetwork(cmd *exec.Cmd, _ string, browser bool) error {
	if browser && !namespaceLoopback() {
		return isolateWithBubblewrap(cmd)
	}
	return isolateWithNamespaces(cmd, browser)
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

func probeNamespaceLoopback() bool {
	target, err := exec.LookPath("true")
	if err != nil {
		return true
	}
	probe := exec.Command(target)
	if err := isolateWithNamespaces(probe, true); err != nil {
		return false
	}
	return probe.Run() == nil
}

func SetNamespaceLoopbackForTest(allowed bool) func() {
	previous := namespaceLoopback
	namespaceLoopback = func() bool { return allowed }
	return func() { namespaceLoopback = previous }
}

func isolateWithNamespaces(cmd *exec.Cmd, browser bool) error {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	attr := cmd.SysProcAttr
	attr.Cloneflags |= syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET
	attr.UidMappings = []syscall.SysProcIDMap{{ContainerID: os.Geteuid(), HostID: os.Geteuid(), Size: 1}}
	attr.GidMappings = []syscall.SysProcIDMap{{ContainerID: os.Getegid(), HostID: os.Getegid(), Size: 1}}
	attr.GidMappingsEnableSetgroups = false
	if browser {
		attr.UidMappings[0].ContainerID = 0
		attr.GidMappings[0].ContainerID = 0
		attr.Credential = &syscall.Credential{NoSetGroups: true}
		executable, err := os.Executable()
		if err != nil {
			return err
		}
		cmd.Args = append([]string{executable, "web-browser-child", cmd.Path}, cmd.Args[1:]...)
		cmd.Path = executable
	}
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
	const secureNoRoot = 1
	const secureNoRootLocked = 2
	if err := unix.Prctl(unix.PR_SET_SECUREBITS, secureNoRoot|secureNoRootLocked, 0, 0, 0); err != nil {
		return err
	}
	return unix.Exec(args[0], args, os.Environ())
}

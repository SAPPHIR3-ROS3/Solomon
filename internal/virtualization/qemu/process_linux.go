package qemu

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"golang.org/x/sys/unix"
)

func Supported() error {
	if runtime.GOARCH != "amd64" {
		return fmt.Errorf("the qemu engine needs an x86-64 host")
	}
	for _, binary := range []string{System, Image} {
		if _, err := exec.LookPath(binary); err != nil {
			return fmt.Errorf("%s is not installed or not in PATH", binary)
		}
	}
	return nil
}

func Accelerated() bool {
	return unix.Access("/dev/kvm", unix.R_OK|unix.W_OK) == nil
}

func running() ([]Process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var processes []Process
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if owner, ok := info.Sys().(*syscall.Stat_t); !ok || int(owner.Uid) != os.Getuid() {
			continue
		}
		program, err := os.Readlink(procPath(pid, "exe"))
		if err != nil || !strings.Contains(filepath.Base(program), "qemu-system-") {
			continue
		}
		args := arguments(pid)
		if slices.Contains(args, "-avd") || slices.ContainsFunc(args, func(value string) bool { return strings.Contains(value, "id=charmonitor") }) {
			continue
		}
		if len(args) > 0 {
			processes = append(processes, parseProcess(pid, args))
		}
	}
	slices.SortFunc(processes, func(a, b Process) int { return a.PID - b.PID })
	return processes, nil
}

func procPath(pid int, name string) string {
	return filepath.Join("/proc", strconv.Itoa(pid), name)
}

func arguments(pid int) []string {
	data, err := os.ReadFile(procPath(pid, "cmdline"))
	if err != nil || len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func (p Process) alive() bool { return slices.Equal(arguments(p.PID), p.Args) }

func (p Process) openFiles() []string {
	directory := procPath(p.PID, "fd")
	entries, _ := os.ReadDir(directory)
	var files []string
	for _, entry := range entries {
		if target, err := os.Readlink(filepath.Join(directory, entry.Name())); err == nil && filepath.IsAbs(target) && !strings.HasPrefix(target, "/dev/") {
			files = append(files, target)
		}
	}
	return files
}

func (p Process) Serial() string {
	if p.serial == "" || filepath.IsAbs(p.serial) {
		return p.serial
	}
	for _, file := range p.openFiles() {
		if strings.HasSuffix(file, "/"+filepath.Clean(p.serial)) {
			return file
		}
	}
	return ""
}

func (p Process) socketPaths() []string {
	if p.socket == "" || filepath.IsAbs(p.socket) {
		return []string{p.socket}
	}
	var paths []string
	add := func(directory string) {
		if path := filepath.Join(directory, p.socket); !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	if directory, err := os.Readlink(procPath(p.PID, "cwd")); err == nil {
		add(directory)
	}
	for _, file := range p.openFiles() {
		add(filepath.Dir(file))
	}
	return paths
}

func peerPID(conn net.Conn) (int, error) {
	peer, err := peercred.Of(conn.(*net.UnixConn))
	return peer.PID, err
}

type processHandle struct{ fd int }

func openProcess(pid int) (processHandle, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return processHandle{}, ErrStopped
	}
	return processHandle{fd}, os.NewSyscallError("pidfd_open", err)
}

func (h processHandle) close() { _ = unix.Close(h.fd) }

func (h processHandle) terminate() error {
	err := unix.PidfdSendSignal(h.fd, unix.SIGTERM, nil, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	return os.NewSyscallError("pidfd_send_signal", err)
}

func (h processHandle) wait(ctx context.Context) error {
	canceled, cancel, err := os.Pipe()
	if err != nil {
		return err
	}
	defer canceled.Close()
	defer cancel.Close()
	defer context.AfterFunc(ctx, func() { _ = cancel.Close() })()
	files := []unix.PollFd{{Fd: int32(h.fd), Events: unix.POLLIN}, {Fd: int32(canceled.Fd()), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(files, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return os.NewSyscallError("poll", err)
		}
		if files[0].Revents != 0 {
			return nil
		}
		return ctx.Err()
	}
}

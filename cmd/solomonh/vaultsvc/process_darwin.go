package vaultsvc

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/vaultsvc/machosign"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"golang.org/x/sys/unix"
)

// DaemonDirectory is the directory of the daemon copies, next to solomonh in
// /Library/PrivilegedHelperTools.
const DaemonDirectory = "org.solomon.daemon"

// place installs the daemon image. The signed one gets an ad-hoc signature
// with the hardened runtime: macOS then refuses debuggers, task ports and
// injected libraries, also from the user the daemon belongs to.
func (l *Launcher) place(stage, dir string) error {
	target := filepath.Join(dir, imageName)
	if !l.Unsigned {
		if err := ensureDir(filepath.Join(dir, childproc.HardenedDir)); err != nil {
			return err
		}
		if err := machosign.Harden(stage, "org.solomon.daemon"); err != nil {
			return err
		}
		target = filepath.Join(dir, childproc.HardenedDir, imageName)
	}
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	return os.Rename(stage, target)
}

func processImage(pid int) (string, error) {
	const callPIDInfo, pidPathInfo, pathMax = 2, 11, 4096
	buffer := make([]byte, pathMax)
	n, _, errno := unix.Syscall6(unix.SYS_PROC_INFO, callPIDInfo, uintptr(pid), pidPathInfo, 0, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if errno != 0 {
		return "", errno
	}
	path, _, _ := bytes.Cut(buffer, []byte{0})
	if n == 0 && len(path) == 0 {
		return "", errors.New("unknown process image")
	}
	return string(path), nil
}

func processOwner(pid int) (uint32, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, err
	}
	if info.Eproc.Pcred.P_ruid != info.Eproc.Ucred.Uid || info.Eproc.Pcred.P_svuid != info.Eproc.Ucred.Uid {
		return 0, errors.New("the process changes identity")
	}
	return info.Eproc.Ucred.Uid, nil
}

// Code signing flags of a process (cs_blobs.h).
const (
	codeValid        = 0x00000001
	codeGetTaskAllow = 0x00000004
	codeRuntime      = 0x00010000
	codeDebugged     = 0x10000000
)

// hardened checks that the kernel still enforces the hardened runtime.
func hardened(pid int, _ uint32) error {
	const operationStatus = 0
	var flags uint32
	if _, _, errno := unix.Syscall6(unix.SYS_CSOPS, uintptr(pid), operationStatus, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags), 0, 0); errno != 0 {
		return errno
	}
	if flags&(codeValid|codeRuntime) != codeValid|codeRuntime || flags&(codeGetTaskAllow|codeDebugged) != 0 {
		return errors.New("its memory is open to other processes")
	}
	return nil
}

func clientAccount(client peercred.Peer) (account, error) {
	// The sandbox profiles of Solomon close the vault socket.
	id := strconv.FormatUint(uint64(client.UID), 10)
	found, err := user.LookupId(id)
	if err != nil {
		return account{}, err
	}
	gid, err := strconv.ParseUint(found.Gid, 10, 32)
	if err != nil {
		return account{}, err
	}
	result := account{UID: client.UID, GID: uint32(gid), Groups: []int{int(gid)}}
	groups, err := found.GroupIds()
	if err != nil {
		return account{}, err
	}
	for _, value := range groups {
		group, err := strconv.Atoi(value)
		if err == nil && group != int(gid) && len(result.Groups) < maxGroups {
			result.Groups = append(result.Groups, group)
		}
	}
	return result, nil
}

const maxGroups = 16

// setGroups also names the user, so macOS finds the memberships past the
// sixteenth in its directory, as it does after a login.
func setGroups(account account) error {
	groups := make([]uint32, len(account.Groups))
	for index, group := range account.Groups {
		groups[index] = uint32(group)
	}
	if len(groups) == 0 {
		return syscall.EINVAL
	}
	if _, _, errno := unix.Syscall(unix.SYS_INITGROUPS, uintptr(len(groups)), uintptr(unsafe.Pointer(&groups[0])), uintptr(account.UID)); errno != 0 {
		return errno
	}
	return nil
}

// startCommand runs ExecDaemon in the login session of client: launchctl
// gives it the Mach services of the user (pasteboard, Keychain, notifications)
// and then replaces itself, so the process ID stays the same.
func startCommand(client peercred.Peer, prepare func(string, ...string) *exec.Cmd) (*exec.Cmd, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	command := prepare("/bin/launchctl", "asuser", strconv.FormatUint(uint64(client.UID), 10), executable, "daemon-exec")
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command, command.Start()
}

package vaultsvc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/peercred"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// DaemonDirectory is the directory of the daemon copies, next to solomonh.
const DaemonDirectory = "daemon"

// place installs two copies. The daemon runs from the one nobody but root may
// read: from the first instruction Linux then closes its memory, descriptors
// and environment to the other processes of the user. Its children run the
// readable one and stay ordinary processes.
func (l *Launcher) place(stage, dir string) error {
	readable := filepath.Join(dir, imageName)
	if err := errors.Join(os.Chmod(stage, 0o755), os.Rename(stage, readable)); err != nil || l.Unsigned {
		return err
	}
	hidden := filepath.Join(dir, childproc.HardenedDir)
	if err := ensureDir(hidden); err != nil {
		return err
	}
	return copyExecuteOnly(readable, filepath.Join(hidden, imageName))
}

func copyExecuteOnly(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	stage, err := os.CreateTemp(filepath.Dir(to), ".stage-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	_, err = io.Copy(stage, source)
	if err := errors.Join(err, stage.Chmod(0o711), stage.Close()); err != nil {
		return err
	}
	return os.Rename(stage.Name(), to)
}

func processImage(pid int) (string, error) {
	return os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
}

func processOwner(pid int) (uint32, error) {
	fields, err := statusFields(pid)
	if err != nil {
		return 0, err
	}
	return singleID(fields["Uid"])
}

// hardened checks that no debugger holds the process and that its /proc
// entries belong to root, as they do while it is not dumpable.
func hardened(pid int, uid uint32) error {
	fields, err := statusFields(pid)
	if err != nil {
		return err
	}
	if tracer := fields["TracerPid"]; len(tracer) != 1 || tracer[0] != "0" {
		return errors.New("it runs under a debugger")
	}
	info, err := os.Stat(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); uid != 0 && (!ok || stat.Uid != 0) {
		return errors.New("its memory is open to other processes")
	}
	return nil
}

func statusFields(pid int) (map[string][]string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return nil, err
	}
	fields := map[string][]string{}
	for line := range strings.Lines(string(data)) {
		if name, value, ok := strings.Cut(line, ":"); ok {
			fields[name] = strings.Fields(value)
		}
	}
	return fields, nil
}

// singleID returns the real, effective, saved and file system ID when they
// are the same.
func singleID(values []string) (uint32, error) {
	if len(values) != 4 || values[0] != values[1] || values[0] != values[2] || values[0] != values[3] {
		return 0, errors.New("the process changes identity")
	}
	id, err := strconv.ParseUint(values[0], 10, 32)
	return uint32(id), err
}

// clientAccount returns the identity of client. A sandboxed command, which has
// its own user or network namespace, may not start a daemon outside it.
func clientAccount(client peercred.Peer) (account, error) {
	for _, name := range []string{"user", "net"} {
		own, err := os.Readlink("/proc/self/ns/" + name)
		if err != nil {
			return account{}, err
		}
		if other, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/%s", client.PID, name)); err != nil || other != own {
			return account{}, &vault.Error{Code: vault.CodeDenied, Message: "a sandboxed process may not start the daemon"}
		}
	}
	fields, err := statusFields(client.PID)
	if err != nil {
		return account{}, err
	}
	uid, err := singleID(fields["Uid"])
	if err != nil {
		return account{}, err
	}
	if uid != client.UID {
		return account{}, vault.ErrDenied
	}
	gid, err := singleID(fields["Gid"])
	if err != nil {
		return account{}, err
	}
	result := account{UID: uid, GID: gid, Groups: []int{}}
	for _, value := range fields["Groups"] {
		group, err := strconv.Atoi(value)
		if err != nil {
			return account{}, err
		}
		result.Groups = append(result.Groups, group)
	}
	return result, nil
}

func setGroups(account account) error { return syscall.Setgroups(account.Groups) }

// startCommand forks ExecDaemon into the control group of client, so the
// daemon belongs to the session of the user and not to the service: desktop
// authorization finds it there, and stopping the service leaves it running.
func startCommand(client peercred.Peer, prepare func(string, ...string) *exec.Cmd) (*exec.Cmd, error) {
	group, err := os.Open(clientControlGroup(client.PID))
	if err == nil {
		defer group.Close()
		command := prepare("/proc/self/exe", "daemon-exec")
		command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, UseCgroupFD: true, CgroupFD: int(group.Fd())}
		if command.Start() == nil {
			return command, nil
		}
	}
	command := prepare("/proc/self/exe", "daemon-exec")
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return command, command.Start()
}

func clientControlGroup(pid int) string {
	data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	for line := range strings.Lines(string(data)) {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), "0::"); ok {
			return filepath.Join("/sys/fs/cgroup", path)
		}
	}
	return ""
}

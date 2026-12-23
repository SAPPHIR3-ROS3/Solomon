//go:build linux || darwin

package vaultsvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// account is the identity a daemon runs with.
type account struct {
	UID    uint32
	GID    uint32
	Groups []int
}

// daemonSpec tells ExecDaemon what to become.
type daemonSpec struct {
	Account account
	Umask   int
	Dir     string
	Image   string
	Args    []string
	Env     []string
}

// ExecDaemon turns this root process into the daemon: it reads a daemonSpec
// from descriptor 3, gives up its privileges and executes the image. The
// descriptor 4 closes on success and carries the reason otherwise.
func ExecDaemon() error {
	specFile, status := os.NewFile(3, "spec"), os.NewFile(4, "status")
	if specFile == nil || status == nil {
		return errors.New("daemon-exec is started by the solomonh service only")
	}
	unix.CloseOnExec(4)
	err := func() error {
		var spec daemonSpec
		data, err := io.ReadAll(specFile)
		if err == nil {
			err = json.Unmarshal(data, &spec)
		}
		if err := errors.Join(err, specFile.Close()); err != nil {
			return err
		}
		return spec.exec()
	}()
	_, _ = io.WriteString(status, err.Error())
	return err
}

func (s daemonSpec) exec() error {
	// A session leader already when solomonh could ask for it at fork.
	_, _ = syscall.Setsid()
	syscall.Umask(s.Umask)
	if err := setGroups(s.Account); err != nil {
		return fmt.Errorf("set the groups: %w", err)
	}
	if err := syscall.Setgid(int(s.Account.GID)); err != nil {
		return fmt.Errorf("set the group: %w", err)
	}
	if err := syscall.Setuid(int(s.Account.UID)); err != nil {
		return fmt.Errorf("set the user: %w", err)
	}
	if s.Account.UID != 0 && syscall.Setuid(0) == nil {
		return errors.New("the privileges were not given up")
	}
	// Opened as the user, like everything from here on.
	if s.Dir == "" || os.Chdir(s.Dir) != nil {
		if err := os.Chdir("/"); err != nil {
			return err
		}
	}
	return fmt.Errorf("execute %s: %w", s.Image, syscall.Exec(s.Image, s.Args, s.Env))
}

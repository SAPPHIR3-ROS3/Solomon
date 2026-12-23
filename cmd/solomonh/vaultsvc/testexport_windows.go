//go:build windows

package vaultsvc

import (
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"golang.org/x/sys/windows"
)

// LockDirForTest opens path as vaultDir does and returns the close function.
func LockDirForTest(path string) (func(), error) {
	h, err := lockDir(path)
	if err != nil {
		return nil, err
	}
	return func() { _ = windows.CloseHandle(h) }, nil
}

var EnvironmentBlockForTest = environmentBlock

// NewLauncherForTest returns a launcher over root that adopts the daemons
// recorded there, as the service does when it starts.
func NewLauncherForTest(root string, unsigned bool) *Launcher {
	launcher := &Launcher{Root: root, Unsigned: unsigned, daemons: map[uint32]*daemon{}}
	launcher.adopt()
	return launcher
}

// RecordForTest records pid as a daemon of launcher without starting it.
func RecordForTest(launcher *Launcher, pid uint32, digest string, createdOffset int64) error {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	created, err := processCreated(process)
	if err != nil {
		return err
	}
	sid, err := processUser(process)
	if err != nil {
		return err
	}
	return launcher.writeRecords([]daemonRecord{{PID: pid, Created: created + createdOffset, SID: sid, Digest: digest, Unsigned: launcher.Unsigned}})
}

// StartForTest starts image as solomonh starts the daemon, for the user of the
// given token. With no token it uses the one of this process and leaves out the
// raised integrity level, which only LocalSystem may set. The handle must be
// closed.
func StartForTest(image string, request *vault.Launch, user windows.Token, unsigned bool) (windows.Handle, uint32, error) {
	client := &launchClient{}
	defer func() { client.close() }()
	prepare := client.protect
	if user == 0 {
		prepare = client.keepOrdinary
		if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY, &user); err != nil {
			return 0, 0, err
		}
		defer user.Close()
	}
	err := client.fromToken(user)
	if err == nil && !unsigned {
		err = prepare()
	}
	if err != nil {
		return 0, 0, err
	}
	if client.executable, err = os.Open(image); err != nil {
		return 0, 0, err
	}
	if client.log, err = openLog(request.Log); err != nil {
		return 0, 0, err
	}
	return (&Launcher{Unsigned: unsigned}).start(client, image, request)
}

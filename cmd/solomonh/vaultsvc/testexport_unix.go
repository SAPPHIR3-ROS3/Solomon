//go:build linux || darwin

package vaultsvc

import (
	"errors"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
)

// OpenVaultDirForTest opens the vault directory in home as the service does
// and returns the path its files are reached through.
func OpenVaultDirForTest(home string, owner, service uint32) (string, func() error, error) {
	dir, err := openVaultDir(home, owner, service)
	if err != nil {
		return "", nil, err
	}
	return dir.path, dir.file.Close, nil
}

// LoaderSafeForTest and UniqueEnvForTest prepare the environment of a daemon.
var (
	LoaderSafeForTest = loaderSafe
	UniqueEnvForTest  = uniqueEnv
)

// NewLauncherForTest returns a launcher over root that adopts the daemons
// recorded there, as the service does when it starts.
func NewLauncherForTest(root string, unsigned bool) *Launcher {
	launcher := &Launcher{Root: root, Unsigned: unsigned, daemons: map[uint32]*daemon{}}
	launcher.adopt()
	return launcher
}

// PlaceForTest installs image as the daemon copy digest and returns the file
// a daemon runs from.
func PlaceForTest(launcher *Launcher, image, digest string) (string, error) {
	dir := launcher.Root + "/" + digest
	if err := ensureDir(dir); err != nil {
		return "", err
	}
	return launcher.image(digest, launcher.Unsigned), launcher.place(image, dir)
}

// RecordForTest records pid as a daemon of launcher without starting it.
// reused gives it the identity of an earlier process with the same ID.
func RecordForTest(launcher *Launcher, pid uint32, digest string, reused bool) error {
	identity := processidentity.Read(int(pid))
	if identity == "" {
		return errors.New("no such process")
	}
	if reused {
		identity += "-earlier"
	}
	owner, err := processOwner(int(pid))
	if err != nil {
		return err
	}
	return launcher.writeRecords([]daemonRecord{{PID: pid, Identity: identity, UID: owner, Digest: digest, Unsigned: launcher.Unsigned}})
}

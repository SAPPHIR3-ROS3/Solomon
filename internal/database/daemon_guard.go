package database

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/gofrs/flock"
)

var ErrDaemonOutdated = errors.New("the running Solomon daemon uses an older database version; restart it with: solomon server restart")

var daemonHome struct {
	sync.Mutex
	path string
}

func DaemonLockPath(home string) string {
	return filepath.Join(home, "run", "server", "daemon.lock")
}

func ServeAsDaemon(home string) (release func()) {
	setDaemonHome(home)
	return func() { setDaemonHome("") }
}

func setDaemonHome(home string) {
	daemonHome.Lock()
	defer daemonHome.Unlock()
	daemonHome.path = home
}

func isDaemonOf(home string) bool {
	daemonHome.Lock()
	defer daemonHome.Unlock()
	absolute, err := filepath.Abs(home)
	return err == nil && daemonHome.path != "" && filepath.Clean(daemonHome.path) == absolute
}

func allowMigration(home string) error {
	if isDaemonOf(home) {
		return nil
	}
	path := DaemonLockPath(home)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	lock := flock.New(path)
	defer lock.Close()
	free, err := lock.TryRLock()
	if err != nil {
		return fmt.Errorf("check the running Solomon daemon: %w", err)
	}
	if !free {
		return ErrDaemonOutdated
	}
	return nil
}

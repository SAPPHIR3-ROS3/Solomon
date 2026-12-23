package updater

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

// A detached coordinator must outlive the daemon-owned PTY requesting /upgrade.
func launchCoordinatedUpdate(tag string) error {
	return launchUpdateCoordinator(tag, "", "")
}

// LaunchPreparedUpdate hands a verified download to the detached coordinator.
func LaunchPreparedUpdate(tag, staged, target string) error {
	return launchUpdateCoordinator(tag, staged, target)
}

func launchUpdateCoordinator(tag, staged, target string) error {
	executable, err := childproc.Executable()
	if err != nil {
		return err
	}
	installedCLI := executable
	if configured := os.Getenv("SOLOMON_BINARY"); configured != "" {
		installedCLI = configured
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	logDir := filepath.Join(home, "logs", "update")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(logDir, "update.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	args := []string{"__upgrade-runtime", tag, strconv.Itoa(os.Getpid())}
	if staged != "" && target != "" {
		args = append(args, staged, target)
	}
	if _, err := StartDetachedHelper(args, []string{"SOLOMON_BINARY=" + installedCLI}, log); err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "Solomon update coordinator started; progress: %s\n", log.Name())
	return nil
}

// StartDetachedHelper runs this executable with args in a new session whose
// output goes to log, so it outlives the daemon and the PTY that requested it.
// On Windows it runs from a copy because the installed executable is replaced.
func StartDetachedHelper(args, env []string, log *os.File) (int, error) {
	executable, err := childproc.Executable()
	if err != nil {
		return 0, err
	}
	if runtime.GOOS == "windows" {
		logDir := filepath.Dir(log.Name())
		// Remove copies left by previous completed helpers; running .exe files
		// remain locked and cannot be removed here.
		oldCopies, _ := filepath.Glob(filepath.Join(logDir, "coordinator-*.exe"))
		for _, old := range oldCopies {
			_ = os.Remove(old)
		}
		source, err := os.Open(executable)
		if err != nil {
			return 0, err
		}
		defer source.Close()
		copy, err := os.CreateTemp(logDir, "coordinator-*.exe")
		if err != nil {
			return 0, err
		}
		_, err = io.Copy(copy, source)
		closeErr := copy.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(copy.Name())
			return 0, err
		}
		executable = copy.Name()
	}
	command := childproc.Command(executable, args...)
	command.Env = append(os.Environ(), env...)
	command.Stdout, command.Stderr = log, log
	configureCoordinator(command)
	err = command.Start()
	if err != nil && retryWithoutBreakaway(command, err) {
		retry := childproc.Command(executable, args...)
		retry.Env, retry.Stdout, retry.Stderr, retry.SysProcAttr = command.Env, log, log, command.SysProcAttr
		command = retry
		err = command.Start()
	}
	if err != nil {
		if runtime.GOOS == "windows" {
			_ = os.Remove(executable)
		}
		return 0, err
	}
	pid := command.Process.Pid
	_ = command.Process.Release()
	return pid, nil
}

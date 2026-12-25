//go:build !windows && !linux && !darwin

package server

import "os"

func startDaemon(executable string, args []string, directory string, logFile *os.File, _ string) (startedDaemon, error) {
	return startDirect(executable, args, directory, logFile)
}

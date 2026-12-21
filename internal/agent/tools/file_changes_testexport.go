package tools

import "time"

// SetFileChangeLockWaitForTest changes how long a tool waits for exclusive
// file change tracking and returns a function restoring the previous wait.
func SetFileChangeLockWaitForTest(wait time.Duration) func() {
	previous := fileChangeLockWait
	fileChangeLockWait = wait
	return func() { fileChangeLockWait = previous }
}

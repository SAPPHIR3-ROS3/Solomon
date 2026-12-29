package app

import "time"

const (
	quitRetry = time.Second
	// The installer waits 20 seconds for a client to exit.
	quitLimit = 10 * time.Second
)

// quitUntilStopped repeats a quit request until the app shuts down. On Windows
// an open window menu or a window being moved swallows the quit message, so a
// single request can be lost. force ends the process when none gets through.
func quitUntilStopped(stopped <-chan struct{}, retry, limit time.Duration, quit, force func()) {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	ticker := time.NewTicker(retry)
	defer ticker.Stop()
	for {
		select {
		case <-stopped:
			return
		default:
		}
		go quit()
		select {
		case <-stopped:
			return
		case <-deadline.C:
			force()
			return
		case <-ticker.C:
		}
	}
}

//go:build !windows

package install

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// removeOnInterrupt deletes path when Ctrl+C at the password prompt, or a
// request to end, stops this process before its cleanup. The signal then has
// its usual effect, before the caller goes on as after a refused password.
func removeOnInterrupt(path string) (stop func()) {
	signals, done, finished := make(chan os.Signal, 1), make(chan struct{}), make(chan struct{})
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		defer close(finished)
		select {
		case received := <-signals:
			_ = os.RemoveAll(path)
			signal.Stop(signals)
			if number, ok := received.(syscall.Signal); ok && syscall.Kill(os.Getpid(), number) == nil {
				time.Sleep(time.Second)
			}
		case <-done:
			signal.Stop(signals)
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}

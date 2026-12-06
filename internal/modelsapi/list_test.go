package modelsapi

import (
	"net"
	"net/url"
	"os"
	"runtime"
	"syscall"
	"testing"
)

func TestIsConnectionRefused(t *testing.T) {
	refused := syscall.ECONNREFUSED
	if runtime.GOOS == "windows" {
		refused = syscall.Errno(10061) // WSAECONNREFUSED
	}
	wrapped := &url.Error{
		Op: "Get",
		Err: &net.OpError{
			Op:  "dial",
			Err: os.NewSyscallError("connect", refused),
		},
	}
	if !isConnectionRefused(wrapped) {
		t.Fatal("wrapped connection refusal was not recognized")
	}
	if isConnectionRefused(syscall.ETIMEDOUT) {
		t.Fatal("timeout was classified as a connection refusal")
	}
}

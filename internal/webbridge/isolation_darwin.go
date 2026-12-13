package webbridge

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func isolateNetwork(cmd *exec.Cmd, socket string, browser bool) error {
	const seatbelt = "/usr/bin/sandbox-exec"
	if _, err := os.Stat(seatbelt); err != nil {
		return fmt.Errorf("managed Web isolation requires the macOS sandbox: %w", err)
	}
	realSocket, err := filepath.EvalSymlinks(socket)
	if err != nil {
		return err
	}
	profile := `(version 1)
 (allow default)
 (deny network*)
 (allow network-outbound (remote unix-socket (path-literal (param "WEB_SOCKET"))))`
	if browser {
		profile += `
 (allow network-bind (local ip "localhost:*"))
 (allow network-inbound (local ip "localhost:*"))
 (allow network-outbound (remote ip "localhost:*"))`
	}
	if !browser {
		profile += "(allow network-outbound (remote unix-socket (path-literal (param \"PROXY_SOCKET\"))))"
	}
	cmd.Args = append([]string{seatbelt, "-D", "WEB_SOCKET=" + realSocket, "-D", "PROXY_SOCKET=" + ProxySocketPath(realSocket), "-p", profile, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = seatbelt
	return nil
}

func RunBrowserChild([]string) error {
	return fmt.Errorf("browser namespace child is available only on Linux")
}

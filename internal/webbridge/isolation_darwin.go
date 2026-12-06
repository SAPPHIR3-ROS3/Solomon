package webbridge

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func isolateProxy(context.Context, *exec.Cmd) (func(), error) {
	return nil, fmt.Errorf("proxy isolation is not used on darwin")
}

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
	cmd.Args = append([]string{seatbelt, "-D", "WEB_SOCKET=" + realSocket, "-p", profile, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = seatbelt
	return nil
}

func RunBrowserChild([]string) error {
	return fmt.Errorf("browser namespace child is available only on Linux")
}

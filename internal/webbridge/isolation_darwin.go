package webbridge

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

func isolateNetwork(cmd *exec.Cmd, socket string, mode namespace, ports portrelay.Access) error {
	browser := mode == namespaceBrowser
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
		profile += "(allow network-bind (local ip \"localhost:*\"))(allow network-inbound (local ip \"localhost:*\"))"
	}
	profile += DarwinPorts(ports)
	if allow := darwinProxyAllow(cmd); allow != "" {
		profile += allow
	}
	cmd.Args = append([]string{seatbelt, "-D", "WEB_SOCKET=" + realSocket, "-D", "PROXY_SOCKET=" + ProxySocketPath(realSocket), "-p", profile, cmd.Path}, cmd.Args[1:]...)
	cmd.Path = seatbelt
	return nil
}

func DarwinPorts(ports portrelay.Access) string {
	profile := ""
	if ports.Server != nil {
		profile = `(allow network-bind (local ip "localhost:*"))(allow network-inbound (local ip "localhost:*"))`
	}
	for _, port := range ports.Ports() {
		profile += fmt.Sprintf("(allow network-outbound (remote ip \"localhost:%d\"))", port)
	}
	return profile
}

func RunBrowserChild([]string) error {
	return fmt.Errorf("browser namespace child is available only on Linux")
}

func darwinProxyAllow(cmd *exec.Cmd) string {
	var profile string
	for _, key := range []string{DarwinProxyEnv, tunnel.ProxyEnv, tunnel.UDPEnv} {
		_, port, err := net.SplitHostPort(getEnvVar(cmd.Env, key))
		if err == nil && port != "" {
			profile += "\n (allow network-outbound (remote ip \"localhost:" + port + "\"))"
		}
	}
	return profile
}

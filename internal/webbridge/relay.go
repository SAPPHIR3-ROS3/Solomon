//go:build linux || windows

package webbridge

import (
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

func RunProxyChild(args []string) int {
	if err := runProxyChild(args); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() >= 0 {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runProxyChild(args []string) error {
	ports := os.Getenv(portrelay.Env)
	if err := portrelay.StartChild(ports); err != nil {
		return err
	}
	if len(args) != 0 && ports != "" && os.Getenv(socketEnv) == "" {
		cmd, err := proxyChildCommand(args)
		if err != nil {
			return err
		}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return runRelayCommand(cmd)
	}
	if len(args) == 0 || os.Getenv(socketEnv) == "" || os.Getenv(relayPasswordEnv) == "" {
		return fmt.Errorf("missing managed proxy configuration")
	}
	socket := ProxySocketPath(os.Getenv(socketEnv))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("start sandbox proxy listener: %w", err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go relayProxyConnection(conn, socket)
		}
	}()
	cmd, err := proxyChildCommand(args)
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	endpoint := url.URL{Scheme: "http", Host: listener.Addr().String(), User: url.UserPassword("solomon", os.Getenv(relayPasswordEnv))}
	ca := &proxyCA{bundlePath: os.Getenv("SSL_CERT_FILE"), certPath: os.Getenv("NODE_EXTRA_CA_CERTS")}
	configureProxyEnv(cmd, endpoint.String(), ca)
	cmd.Env = setEnvVar(cmd.Env, relayPasswordEnv, "")
	forwarding, err := tunnel.StartRelay(tunnel.SocketPath(os.Getenv(socketEnv)))
	if err != nil {
		return err
	}
	defer forwarding.Close()
	closeForwarding, err := configureForwarding(cmd, forwarding.Addr(), "", "", true)
	if err != nil {
		return err
	}
	defer closeForwarding()
	return runRelayCommand(cmd)
}

func relayProxyConnection(client net.Conn, socket string) {
	defer client.Close()
	upstream, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return
	}
	defer upstream.Close()
	uploaded := make(chan struct{})
	go func() {
		_, _ = io.Copy(upstream, client)
		_ = upstream.CloseWrite()
		close(uploaded)
	}()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	<-uploaded
}

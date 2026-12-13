package webbridge

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const socksProxyEnv = "SOLOMON_SOCKS5_PROXY"

func startSOCKS5Tunnel(ctx context.Context) (string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("start SOCKS5 tunnel: %w", err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveSOCKS5Tunnel(ctx, conn)
		}
	}()
	return listener.Addr().String(), func() { _ = listener.Close() }, nil
}

func serveSOCKS5Tunnel(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	host, port, err := readTunnelSOCKS5(conn)
	if err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(port)))
	if err := webaccess.Check(ctx, webaccess.Request{Method: "CONNECT", URL: "tcp://" + target}); err != nil {
		_, _ = conn.Write([]byte{5, 2, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	dialer := net.Dialer{Timeout: 15 * time.Second}
	upstream, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		_, _ = conn.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()
	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})

	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(upstream, conn); done <- struct{}{} }()
	go func() { _, _ = io.Copy(conn, upstream); done <- struct{}{} }()
	<-done
}

func readTunnelSOCKS5(conn net.Conn) (string, uint16, error) {
	var header [2]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return "", 0, err
	}
	if header[0] != 5 {
		return "", 0, fmt.Errorf("expected SOCKS5")
	}
	methods := make([]byte, int(header[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", 0, err
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return "", 0, err
	}
	var req [4]byte
	if _, err := io.ReadFull(conn, req[:]); err != nil {
		return "", 0, err
	}
	if req[0] != 5 || req[1] != 1 {
		_, _ = conn.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return "", 0, fmt.Errorf("unsupported SOCKS5 command")
	}
	var host string
	switch req[3] {
	case 1:
		var addr [4]byte
		if _, err := io.ReadFull(conn, addr[:]); err != nil {
			return "", 0, err
		}
		host = net.IP(addr[:]).String()
	case 3:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return "", 0, err
		}
		buf := make([]byte, int(l[0]))
		if _, err := io.ReadFull(conn, buf); err != nil {
			return "", 0, err
		}
		host = string(buf)
	case 4:
		var addr [16]byte
		if _, err := io.ReadFull(conn, addr[:]); err != nil {
			return "", 0, err
		}
		host = net.IP(addr[:]).String()
	default:
		_, _ = conn.Write([]byte{5, 8, 0, 1, 0, 0, 0, 0, 0, 0})
		return "", 0, fmt.Errorf("unsupported SOCKS5 address type")
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(conn, portBuf[:]); err != nil {
		return "", 0, err
	}
	return host, binary.BigEndian.Uint16(portBuf[:]), nil
}

func configureSOCKS5Env(cmd *exec.Cmd, socksAddr string) {
	env := cmd.Environ()
	socksURL := "socks5h://" + socksAddr
	env = setEnvVar(env, "ALL_PROXY", socksURL)
	env = setEnvVar(env, "all_proxy", socksURL)
	env = setEnvVar(env, socksProxyEnv, socksAddr)
	if exe, err := os.Executable(); err == nil && exe != "" && getEnvVar(env, "GIT_SSH_COMMAND") == "" {
		quoted := strings.ReplaceAll(exe, `\`, `/`)
		env = setEnvVar(env, "GIT_SSH_COMMAND", fmt.Sprintf(`ssh -o ProxyCommand="%s web-connect %%h %%p"`, quoted))
	}
	cmd.Env = env
}

func RunWebConnect(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: solomon web-connect <host> <port>")
	}
	proxyAddr := strings.TrimSpace(os.Getenv(socksProxyEnv))
	if proxyAddr == "" {
		return fmt.Errorf("%s is not set", socksProxyEnv)
	}
	port, err := strconv.Atoi(args[1])
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", args[1])
	}
	conn, err := net.DialTimeout("tcp", proxyAddr, 15*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		return err
	}
	var resp [2]byte
	if _, err := io.ReadFull(conn, resp[:]); err != nil {
		return err
	}
	if resp[0] != 5 || resp[1] != 0 {
		return fmt.Errorf("SOCKS5 handshake rejected")
	}
	host := args[0]
	if len(host) > 255 {
		return fmt.Errorf("hostname too long")
	}
	packet := make([]byte, 0, 7+len(host))
	packet = append(packet, 5, 1, 0, 3, byte(len(host)))
	packet = append(packet, host...)
	packet = append(packet, byte(port>>8), byte(port))
	if _, err := conn.Write(packet); err != nil {
		return err
	}
	var reply [4]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return err
	}
	if reply[0] != 5 || reply[1] != 0 {
		return fmt.Errorf("connection denied by Solomon Web policy (code %d)", reply[1])
	}
	switch reply[3] {
	case 1:
		_, _ = io.CopyN(io.Discard, conn, 6)
	case 3:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err == nil {
			_, _ = io.CopyN(io.Discard, conn, int64(l[0])+2)
		}
	case 4:
		_, _ = io.CopyN(io.Discard, conn, 18)
	}
	done := make(chan error, 2)
	go func() { _, err := io.Copy(conn, os.Stdin); done <- err }()
	go func() { _, err := io.Copy(os.Stdout, conn); done <- err }()
	return <-done
}

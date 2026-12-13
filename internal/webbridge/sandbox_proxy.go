package webbridge

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

func ProxySocketPath(gatewaySocket string) string {
	return filepath.Join(filepath.Dir(gatewaySocket), "proxy.sock")
}

// ConfigureSandboxProxy exposes the daemon's Web proxy through the sandbox's
// private socket directory. The SOCKS connection carries HTTP(S) only. The
// daemon checks each HTTP request and opens all upstream connections itself.
func ConfigureSandboxProxy(ctx context.Context, cmd *exec.Cmd, gatewaySocket string, authorize func(string) error) (func(), error) {
	if runtime.GOOS == "darwin" {
		return configureDarwinSandboxProxy(ctx, cmd)
	}
	dir := filepath.Dir(gatewaySocket)
	ca, err := createProxyCA(dir)
	if err != nil {
		return nil, fmt.Errorf("create sandbox proxy CA: %w", err)
	}
	path := ProxySocketPath(gatewaySocket)
	var socketDir string
	if runtime.GOOS == "windows" && cmd.Dir != "" && !strings.EqualFold(filepath.VolumeName(dir), filepath.VolumeName(cmd.Dir)) {
		// libcurl puts the Unix socket in the URL path, so Windows resolves
		// it on the client's current drive.
		volumeRoot := filepath.VolumeName(cmd.Dir) + string(filepath.Separator)
		socketDir, err = os.MkdirTemp(volumeRoot, ".solomon-web-")
		if os.IsPermission(err) {
			socketDir, err = os.MkdirTemp(cmd.Dir, ".sw-")
		}
		if err != nil {
			return nil, fmt.Errorf("create sandbox proxy directory: %w", err)
		}
		if err := authorize(socketDir); err != nil {
			_ = os.Remove(socketDir)
			return nil, fmt.Errorf("authorize sandbox proxy directory: %w", err)
		}
		path = filepath.Join(socketDir, "p.sock")
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		if socketDir != "" {
			_ = os.Remove(socketDir)
		}
		return nil, fmt.Errorf("start sandbox Web proxy: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	proxy := &interceptProxy{policy: ctx, ca: ca}
	password := rand.Text()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go proxy.serveSOCKS(conn, password)
		}
	}()
	endpoint := url.URL{Scheme: "socks5h", Host: "localhost", Path: filepath.ToSlash(path[len(filepath.VolumeName(path)):])}
	endpoint.User = url.UserPassword("solomon", password)
	configureProxyEnv(cmd, endpoint.String(), ca)
	return func() {
		cancel()
		_ = listener.Close()
		_ = os.Remove(path)
		if socketDir != "" {
			_ = os.Remove(socketDir)
		}
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
	}, nil
}

func (p *interceptProxy) serveSOCKS(conn net.Conn, password string) {
	defer conn.Close()
	stop := context.AfterFunc(p.policy, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	host, port, err := readSOCKSTarget(conn, password)
	if err != nil {
		return
	}
	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	reader := bufio.NewReader(conn)
	first, err := reader.Peek(1)
	if err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(port)))
	if first[0] != 22 { // TLS handshake record
		_ = conn.SetDeadline(time.Time{})
		p.serveHTTPStream(conn, reader, "http", target)
		return
	}
	leaf, err := p.ca.certForHost(host)
	if err != nil {
		return
	}
	tlsConn := tls.Server(&bufferedProxyConn{Conn: conn, reader: reader},
		&tls.Config{Certificates: []tls.Certificate{*leaf}, NextProtos: []string{"http/1.1"}})
	if err := tlsConn.HandshakeContext(p.policy); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})
	p.serveHTTPStream(tlsConn, bufio.NewReader(tlsConn), "https", target)
}

type bufferedProxyConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedProxyConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

func readSOCKSTarget(conn net.Conn, password string) (string, uint16, error) {
	var greeting [2]byte
	if _, err := io.ReadFull(conn, greeting[:]); err != nil {
		return "", 0, err
	}
	if greeting[0] != 5 {
		return "", 0, fmt.Errorf("expected SOCKS5")
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", 0, err
	}
	if !slices.Contains(methods, 2) {
		_, _ = conn.Write([]byte{5, 255})
		return "", 0, fmt.Errorf("SOCKS5 requires local socket authentication")
	}
	if _, err := conn.Write([]byte{5, 2}); err != nil {
		return "", 0, err
	}
	if err := authenticateSOCKS(conn, password); err != nil {
		return "", 0, err
	}
	var request [4]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil {
		return "", 0, err
	}
	if request[0] != 5 || request[1] != 1 || request[2] != 0 {
		return "", 0, fmt.Errorf("expected SOCKS5 CONNECT")
	}
	var length int
	switch request[3] {
	case 1:
		length = net.IPv4len
	case 3:
		if _, err := io.ReadFull(conn, greeting[:1]); err != nil {
			return "", 0, err
		}
		length = int(greeting[0])
	case 4:
		length = net.IPv6len
	default:
		return "", 0, fmt.Errorf("invalid SOCKS5 address type")
	}
	address := make([]byte, length+2)
	if _, err := io.ReadFull(conn, address); err != nil {
		return "", 0, err
	}
	host := string(address[:length])
	if request[3] != 3 {
		host = net.IP(address[:length]).String()
	}
	return host, binary.BigEndian.Uint16(address[length:]), nil
}

func authenticateSOCKS(conn net.Conn, password string) error {
	var header [2]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return err
	}
	if header[0] != 1 {
		return fmt.Errorf("invalid SOCKS5 authentication version")
	}
	userAndLength := make([]byte, int(header[1])+1)
	if _, err := io.ReadFull(conn, userAndLength); err != nil {
		return err
	}
	supplied := make([]byte, int(userAndLength[len(userAndLength)-1]))
	if _, err := io.ReadFull(conn, supplied); err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(supplied, []byte(password)) != 1 {
		_, _ = conn.Write([]byte{1, 1})
		return fmt.Errorf("invalid sandbox proxy credentials")
	}
	_, err := conn.Write([]byte{1, 0})
	return err
}

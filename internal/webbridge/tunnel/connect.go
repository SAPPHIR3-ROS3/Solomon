package tunnel

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	ProxyEnv = "SOLOMON_SOCKS5_PROXY"
	UDPEnv   = "SOLOMON_SOCKS5_UDP"
)

func RunConnect(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: solomon web-connect <host> <port>")
	}
	proxyAddr := strings.TrimSpace(os.Getenv(ProxyEnv))
	if proxyAddr == "" {
		return fmt.Errorf("%s is not set", ProxyEnv)
	}
	port, err := strconv.Atoi(args[1])
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q", args[1])
	}
	address, err := encodeDomain(args[0], uint16(port))
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("tcp", proxyAddr, handshakeTimeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * handshakeTimeout))
	if _, err := conn.Write([]byte{socksVersion, 1, 0}); err != nil {
		return err
	}
	var method [2]byte
	if _, err := io.ReadFull(conn, method[:]); err != nil {
		return err
	}
	if method[0] != socksVersion || method[1] != 0 {
		return fmt.Errorf("SOCKS5 handshake rejected")
	}
	if _, err := conn.Write(append([]byte{socksVersion, commandConnect, 0}, address...)); err != nil {
		return err
	}
	code, err := readReply(conn)
	if err != nil {
		return err
	}
	if code != replySucceeded {
		return fmt.Errorf("connection denied by Solomon Web policy (code %d)", code)
	}
	_ = conn.SetDeadline(time.Time{})
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		closeWrite(conn)
	}()
	_, err = io.Copy(os.Stdout, conn)
	return err
}

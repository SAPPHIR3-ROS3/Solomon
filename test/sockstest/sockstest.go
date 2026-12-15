package sockstest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

func header(command byte, target netip.AddrPort) []byte {
	ip := target.Addr().As4()
	packet := append([]byte{5, 1, 0, 5, command, 0, 1}, ip[:]...)
	return binary.BigEndian.AppendUint16(packet, target.Port())
}

func Request(proxy string, command byte, target string) (net.Conn, byte, netip.AddrPort, error) {
	conn, err := net.DialTimeout("tcp", proxy, 3*time.Second)
	if err != nil {
		return nil, 0, netip.AddrPort{}, err
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	reply := make([]byte, 12)
	if _, err := conn.Write(header(command, netip.MustParseAddrPort(target))); err == nil {
		_, err = io.ReadFull(conn, reply)
	}
	if err != nil {
		conn.Close()
		return nil, 0, netip.AddrPort{}, err
	}
	_ = conn.SetDeadline(time.Time{})
	bound := netip.AddrPortFrom(netip.AddrFrom4([4]byte(reply[6:10])), binary.BigEndian.Uint16(reply[10:12]))
	return conn, reply[3], bound, nil
}

func Connect(proxy, target string) (net.Conn, error) {
	conn, code, _, err := Request(proxy, 1, target)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		conn.Close()
		return nil, fmt.Errorf("SOCKS5 CONNECT %s reply %d", target, code)
	}
	return conn, nil
}

func Datagram(proxy, target string, payload []byte) ([]byte, error) {
	control, code, relay, err := Request(proxy, 3, "0.0.0.0:0")
	if err != nil {
		return nil, err
	}
	defer control.Close()
	if code != 0 {
		return nil, fmt.Errorf("SOCKS5 UDP ASSOCIATE reply %d", code)
	}
	if relay.Addr().IsUnspecified() {
		relay = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), relay.Port())
	}
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	defer client.Close()
	destination := netip.MustParseAddrPort(target)
	ip := destination.Addr().As4()
	packet := binary.BigEndian.AppendUint16(append([]byte{0, 0, 0, 1}, ip[:]...), destination.Port())
	if _, err := client.WriteToUDPAddrPort(append(packet, payload...), relay); err != nil {
		return nil, err
	}
	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	buffer := make([]byte, 2048)
	n, _, err := client.ReadFromUDPAddrPort(buffer)
	if err != nil {
		return nil, fmt.Errorf("UDP reply: %w", err)
	}
	if n < 10 {
		return nil, fmt.Errorf("short UDP reply")
	}
	return buffer[10:n], nil
}

func TCPEcho(proxy, target string) error {
	conn, err := Connect(proxy, target)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("tcp-payload")); err != nil {
		return err
	}
	answer := make([]byte, len("tcp-payload"))
	if _, err := io.ReadFull(conn, answer); err != nil || string(answer) != "tcp-payload" {
		return fmt.Errorf("TCP echo %q: %v", answer, err)
	}
	return nil
}

func UDPEcho(proxy, target string) error {
	reply, err := Datagram(proxy, target, []byte("udp-payload"))
	if err != nil {
		return err
	}
	if !bytes.Equal(reply, []byte("echo:udp-payload")) {
		return fmt.Errorf("unexpected UDP reply %q", reply)
	}
	return nil
}

func EchoServers(t *testing.T) (string, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); _, _ = io.Copy(conn, conn) }()
		}
	}()
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = udp.Close() })
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, addr, err := udp.ReadFromUDPAddrPort(buffer)
			if err != nil {
				return
			}
			_, _ = udp.WriteToUDPAddrPort(append([]byte("echo:"), buffer[:n]...), addr)
		}
	}()
	return listener.Addr().String(), udp.LocalAddr().String()
}

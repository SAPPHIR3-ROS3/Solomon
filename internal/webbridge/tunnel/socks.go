package tunnel

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
)

const (
	socksVersion            = 5
	commandConnect          = 1
	commandAssociate        = 3
	addressIPv4             = 1
	addressDomain           = 3
	addressIPv6             = 4
	replySucceeded          = 0
	replyFailure            = 1
	replyNotAllowed         = 2
	replyHostUnreachable    = 4
	replyCommandUnsupported = 7
	replyAddressUnsupported = 8
	maxDatagram             = 65535
)

type request struct {
	command byte
	host    string
	port    uint16
	raw     []byte
}

func (r request) target() string {
	return net.JoinHostPort(r.host, strconv.Itoa(int(r.port)))
}

func readGreeting(r io.Reader) error {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	if header[0] != socksVersion {
		return fmt.Errorf("expected SOCKS5")
	}
	_, err := io.CopyN(io.Discard, r, int64(header[1]))
	return err
}

func readRequest(r io.Reader) (request, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return request{}, err
	}
	if header[0] != socksVersion {
		return request{}, fmt.Errorf("expected SOCKS5 request")
	}
	host, port, encoded, err := readAddress(r, header[3])
	if err != nil {
		return request{}, err
	}
	raw := append(header[:], encoded...)
	return request{command: header[1], host: host, port: port, raw: raw}, nil
}

func readReply(r io.Reader) (byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, err
	}
	if header[0] != socksVersion {
		return 0, fmt.Errorf("expected SOCKS5 reply")
	}
	if _, _, _, err := readAddress(r, header[3]); err != nil {
		return 0, err
	}
	return header[1], nil
}

func readAddress(r io.Reader, kind byte) (string, uint16, []byte, error) {
	var encoded []byte
	var host string
	switch kind {
	case addressIPv4, addressIPv6:
		size := 4
		if kind == addressIPv6 {
			size = 16
		}
		ip := make([]byte, size)
		if _, err := io.ReadFull(r, ip); err != nil {
			return "", 0, nil, err
		}
		encoded = append(encoded, ip...)
		host = net.IP(ip).String()
	case addressDomain:
		var length [1]byte
		if _, err := io.ReadFull(r, length[:]); err != nil {
			return "", 0, nil, err
		}
		name := make([]byte, int(length[0]))
		if _, err := io.ReadFull(r, name); err != nil {
			return "", 0, nil, err
		}
		encoded = append(append(encoded, length[0]), name...)
		host = string(name)
	default:
		return "", 0, nil, fmt.Errorf("unsupported SOCKS5 address type %d", kind)
	}
	var port [2]byte
	if _, err := io.ReadFull(r, port[:]); err != nil {
		return "", 0, nil, err
	}
	encoded = append(encoded, port[:]...)
	return host, binary.BigEndian.Uint16(port[:]), encoded, nil
}

func writeReply(w io.Writer, code byte, bound netip.AddrPort) error {
	packet := []byte{socksVersion, code, 0}
	packet = append(packet, encodeAddrPort(bound)...)
	_, err := w.Write(packet)
	return err
}

func encodeAddrPort(addr netip.AddrPort) []byte {
	ip := addr.Addr().Unmap()
	var encoded []byte
	if ip.Is6() {
		raw := ip.As16()
		encoded = append([]byte{addressIPv6}, raw[:]...)
	} else {
		raw := netip.IPv4Unspecified().As4()
		if ip.Is4() {
			raw = ip.As4()
		}
		encoded = append([]byte{addressIPv4}, raw[:]...)
	}
	return binary.BigEndian.AppendUint16(encoded, addr.Port())
}

func encodeDomain(host string, port uint16) ([]byte, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return encodeAddrPort(netip.AddrPortFrom(ip, port)), nil
	}
	if len(host) == 0 || len(host) > 255 {
		return nil, fmt.Errorf("invalid host name length")
	}
	encoded := append([]byte{addressDomain, byte(len(host))}, host...)
	return binary.BigEndian.AppendUint16(encoded, port), nil
}

type datagram struct {
	host    string
	port    uint16
	payload []byte
}

func parseDatagram(packet []byte) (datagram, error) {
	if len(packet) < 4 || packet[0] != 0 || packet[1] != 0 {
		return datagram{}, fmt.Errorf("malformed SOCKS5 datagram")
	}
	if packet[2] != 0 {
		return datagram{}, fmt.Errorf("fragmented SOCKS5 datagrams are unsupported")
	}
	reader := &sliceReader{data: packet[3:]}
	var kind [1]byte
	if _, err := io.ReadFull(reader, kind[:]); err != nil {
		return datagram{}, err
	}
	host, port, _, err := readAddress(reader, kind[0])
	if err != nil {
		return datagram{}, err
	}
	return datagram{host: host, port: port, payload: reader.data}, nil
}

func buildDatagram(source netip.AddrPort, payload []byte) []byte {
	packet := append([]byte{0, 0, 0}, encodeAddrPort(source)...)
	return append(packet, payload...)
}

type sliceReader struct {
	data []byte
}

func (r *sliceReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func writeFrame(w io.Writer, packet []byte) error {
	if len(packet) > maxDatagram {
		return fmt.Errorf("datagram too large")
	}
	frame := binary.BigEndian.AppendUint16(make([]byte, 0, len(packet)+2), uint16(len(packet)))
	_, err := w.Write(append(frame, packet...))
	return err
}

func readFrame(r io.Reader) ([]byte, error) {
	var length [2]byte
	if _, err := io.ReadFull(r, length[:]); err != nil {
		return nil, err
	}
	packet := make([]byte, binary.BigEndian.Uint16(length[:]))
	_, err := io.ReadFull(r, packet)
	return packet, err
}

package tunnel

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"sync"
)

type session struct {
	policy  context.Context
	conn    *net.UDPConn
	deliver func([]byte)

	mu        sync.Mutex
	decisions map[string]error
	peers     map[netip.AddrPort]bool
	closed    bool
}

// udpRelayAddr is where relay sessions bind; nil means every interface.
var udpRelayAddr *net.UDPAddr

func newSession(policy context.Context, deliver func([]byte)) (*session, error) {
	conn, err := net.ListenUDP("udp", udpRelayAddr)
	if err != nil {
		return nil, err
	}
	current := &session{policy: policy, conn: conn, deliver: deliver, decisions: map[string]error{}, peers: map[netip.AddrPort]bool{}}
	go current.receive()
	return current, nil
}

func (s *session) send(packet []byte) {
	message, err := parseDatagram(packet)
	if err != nil {
		return
	}
	target := net.JoinHostPort(message.host, strconv.Itoa(int(message.port)))
	if err := s.decide(target); err != nil {
		return
	}
	resolved, err := net.DefaultResolver.LookupNetIP(s.policy, "ip", message.host)
	if err != nil || len(resolved) == 0 {
		return
	}
	destination := netip.AddrPortFrom(resolved[0].Unmap(), message.port)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.peers[destination] = true
	s.mu.Unlock()
	_, _ = s.conn.WriteToUDPAddrPort(message.payload, destination)
}

func (s *session) decide(target string) error {
	s.mu.Lock()
	decision, known := s.decisions[target]
	s.mu.Unlock()
	if known {
		return decision
	}
	decision = Allowed(s.policy, "udp", target)
	s.mu.Lock()
	s.decisions[target] = decision
	s.mu.Unlock()
	return decision
}

func (s *session) receive() {
	buffer := make([]byte, maxDatagram)
	for {
		n, source, err := s.conn.ReadFromUDPAddrPort(buffer)
		if err != nil {
			return
		}
		source = netip.AddrPortFrom(source.Addr().Unmap(), source.Port())
		s.mu.Lock()
		known := s.peers[source]
		s.mu.Unlock()
		if known {
			s.deliver(buildDatagram(source, buffer[:n]))
		}
	}
}

func (s *session) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	_ = s.conn.Close()
}

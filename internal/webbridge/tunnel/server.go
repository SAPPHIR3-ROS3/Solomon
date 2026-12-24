package tunnel

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const handshakeTimeout = 15 * time.Second

type Server struct {
	policy   context.Context
	cancel   context.CancelFunc
	listener net.Listener
	framed   bool
	udp      *net.UDPConn

	mu           sync.Mutex
	associations int
	sessions     map[netip.AddrPort]*session
}

func StartLoopback(policy context.Context) (*Server, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start SOCKS5 tunnel: %w", err)
	}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		_ = listener.Close()
		return nil, fmt.Errorf("start SOCKS5 UDP relay: %w", err)
	}
	server := newServer(policy, listener, false)
	server.udp = udp
	go server.receiveLoopback()
	go server.accept()
	return server, nil
}

func StartUnix(policy context.Context, path string) (*Server, error) {
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("start SOCKS5 tunnel socket: %w", err)
	}
	server := newServer(policy, listener, true)
	go server.accept()
	return server, nil
}

func newServer(policy context.Context, listener net.Listener, framed bool) *Server {
	ctx, cancel := context.WithCancel(policy)
	return &Server{policy: ctx, cancel: cancel, listener: listener, framed: framed, sessions: map[netip.AddrPort]*session{}}
}

func (s *Server) Addr() string {
	return s.listener.Addr().String()
}

func (s *Server) UDPAddr() string {
	if s.udp == nil {
		return ""
	}
	return s.udp.LocalAddr().String()
}

func (s *Server) Close() {
	s.cancel()
	_ = s.listener.Close()
	if s.udp != nil {
		_ = s.udp.Close()
	}
	s.mu.Lock()
	for client, current := range s.sessions {
		current.close()
		delete(s.sessions, client)
	}
	s.mu.Unlock()
	if s.framed {
		_ = os.Remove(s.listener.Addr().String())
	}
}

func (s *Server) accept() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.serve(conn)
	}
}

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	stop := context.AfterFunc(s.policy, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(handshakeTimeout))
	if err := readGreeting(conn); err != nil {
		return
	}
	if _, err := conn.Write([]byte{socksVersion, 0}); err != nil {
		return
	}
	req, err := readRequest(conn)
	if err != nil {
		_ = writeReply(conn, replyAddressUnsupported, netip.AddrPort{})
		return
	}
	switch req.command {
	case commandConnect:
		s.connect(conn, req)
	case commandAssociate:
		_ = conn.SetDeadline(time.Time{})
		if s.framed {
			s.associateFramed(conn)
		} else {
			s.associateLoopback(conn)
		}
	default:
		_ = writeReply(conn, replyCommandUnsupported, netip.AddrPort{})
	}
}

func (s *Server) connect(conn net.Conn, req request) {
	_ = conn.SetDeadline(time.Time{})
	err := Allowed(s.policy, "tcp", req.target())
	_ = conn.SetDeadline(time.Now().Add(2 * handshakeTimeout))
	if err != nil {
		_ = writeReply(conn, replyNotAllowed, netip.AddrPort{})
		return
	}
	dialer := net.Dialer{Timeout: handshakeTimeout}
	upstream, err := dialer.DialContext(s.policy, "tcp", req.target())
	if err != nil {
		_ = writeReply(conn, replyHostUnreachable, netip.AddrPort{})
		return
	}
	defer upstream.Close()
	stop := context.AfterFunc(s.policy, func() { _ = upstream.Close() })
	defer stop()
	bound, _ := netip.ParseAddrPort(upstream.LocalAddr().String())
	if err := writeReply(conn, replySucceeded, bound); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})
	pipe(conn, upstream)
}

func (s *Server) associateFramed(conn net.Conn) {
	var writes sync.Mutex
	current, err := newSession(s.policy, func(packet []byte) {
		writes.Lock()
		defer writes.Unlock()
		_ = writeFrame(conn, packet)
	})
	if err != nil {
		_ = writeReply(conn, replyFailure, netip.AddrPort{})
		return
	}
	defer current.close()
	if err := writeReply(conn, replySucceeded, netip.AddrPortFrom(netip.IPv4Unspecified(), 0)); err != nil {
		return
	}
	for {
		packet, err := readFrame(conn)
		if err != nil {
			return
		}
		current.send(packet)
	}
}

func (s *Server) associateLoopback(conn net.Conn) {
	bound, err := netip.ParseAddrPort(s.udp.LocalAddr().String())
	if err != nil {
		_ = writeReply(conn, replyFailure, netip.AddrPort{})
		return
	}
	s.mu.Lock()
	s.associations++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.associations--
		if s.associations > 0 {
			return
		}
		for client, current := range s.sessions {
			current.close()
			delete(s.sessions, client)
		}
	}()
	if err := writeReply(conn, replySucceeded, bound); err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, conn)
}

func (s *Server) receiveLoopback() {
	buffer := make([]byte, maxDatagram)
	for {
		n, client, err := s.udp.ReadFromUDPAddrPort(buffer)
		if err != nil {
			return
		}
		client = netip.AddrPortFrom(client.Addr().Unmap(), client.Port())
		if !client.Addr().IsLoopback() {
			continue
		}
		current := s.loopbackSession(client)
		if current == nil {
			continue
		}
		current.send(append([]byte(nil), buffer[:n]...))
	}
}

func (s *Server) loopbackSession(client netip.AddrPort) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.associations == 0 {
		return nil
	}
	if current := s.sessions[client]; current != nil {
		return current
	}
	current, err := newSession(s.policy, func(packet []byte) {
		_, _ = s.udp.WriteToUDPAddrPort(packet, client)
	})
	if err != nil {
		return nil
	}
	s.sessions[client] = current
	return current
}

func Allowed(ctx context.Context, scheme, target string) error {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	if cfg, err := config.LoadOptional(); err == nil {
		if denied, rule := webaccess.DomainBlocked(host, config.EffectiveWebFetchBlockedDomains(cfg)); denied {
			return fmt.Errorf("domain blocked (%s): %s", rule, host)
		}
	}
	method := "CONNECT"
	if scheme == "udp" {
		method = "UDP"
	}
	return webaccess.Check(ctx, webaccess.Request{Method: method, URL: (&url.URL{Scheme: scheme, Host: target}).String()})
}

func SocketPath(gatewaySocket string) string {
	return filepath.Join(filepath.Dir(gatewaySocket), "tunnel.sock")
}

func pipe(left, right net.Conn) {
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(right, left); closeWrite(right); done <- struct{}{} }()
	go func() { _, _ = io.Copy(left, right); closeWrite(left); done <- struct{}{} }()
	<-done
	<-done
}

func closeWrite(conn net.Conn) {
	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
		return
	}
	_ = conn.Close()
}

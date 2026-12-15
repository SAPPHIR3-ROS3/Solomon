package tunnel

import (
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

type Relay struct {
	listener net.Listener
	socket   string
}

func StartRelay(socket string) (*Relay, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("start SOCKS5 relay: %w", err)
	}
	relay := &Relay{listener: listener, socket: socket}
	go relay.accept()
	return relay, nil
}

func (r *Relay) Addr() string {
	return r.listener.Addr().String()
}

func (r *Relay) Close() {
	_ = r.listener.Close()
}

func (r *Relay) accept() {
	for {
		conn, err := r.listener.Accept()
		if err != nil {
			return
		}
		go r.serve(conn)
	}
}

func (r *Relay) serve(conn net.Conn) {
	defer conn.Close()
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
	if req.command != commandConnect && req.command != commandAssociate {
		_ = writeReply(conn, replyCommandUnsupported, netip.AddrPort{})
		return
	}
	upstream, err := r.open(req)
	if err != nil {
		_ = writeReply(conn, replyFailure, netip.AddrPort{})
		return
	}
	defer upstream.Close()
	if req.command == commandConnect {
		_ = conn.SetDeadline(time.Time{})
		pipe(conn, upstream)
		return
	}
	code, err := readReply(upstream)
	if err != nil || code != replySucceeded {
		if err != nil {
			code = replyFailure
		}
		_ = writeReply(conn, code, netip.AddrPort{})
		return
	}
	_ = conn.SetDeadline(time.Time{})
	relayDatagrams(conn, upstream)
}

func (r *Relay) open(req request) (net.Conn, error) {
	upstream, err := net.DialTimeout("unix", r.socket, handshakeTimeout)
	if err != nil {
		return nil, err
	}
	_ = upstream.SetDeadline(time.Now().Add(handshakeTimeout))
	if _, err := upstream.Write([]byte{socksVersion, 1, 0}); err != nil {
		_ = upstream.Close()
		return nil, err
	}
	var method [2]byte
	if _, err := io.ReadFull(upstream, method[:]); err != nil || method[0] != socksVersion || method[1] != 0 {
		_ = upstream.Close()
		return nil, fmt.Errorf("SOCKS5 tunnel handshake rejected")
	}
	if _, err := upstream.Write(req.raw); err != nil {
		_ = upstream.Close()
		return nil, err
	}
	_ = upstream.SetDeadline(time.Time{})
	return upstream, nil
}

func relayDatagrams(control, upstream net.Conn) {
	local, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		_ = writeReply(control, replyFailure, netip.AddrPort{})
		return
	}
	defer local.Close()
	bound, _ := netip.ParseAddrPort(local.LocalAddr().String())
	if err := writeReply(control, replySucceeded, bound); err != nil {
		return
	}
	var client atomic.Pointer[netip.AddrPort]
	var writes sync.Mutex
	done := make(chan struct{}, 3)
	go func() {
		buffer := make([]byte, maxDatagram)
		for {
			n, source, err := local.ReadFromUDPAddrPort(buffer)
			if err != nil {
				break
			}
			client.Store(&source)
			writes.Lock()
			err = writeFrame(upstream, buffer[:n])
			writes.Unlock()
			if err != nil {
				break
			}
		}
		done <- struct{}{}
	}()
	go func() {
		for {
			packet, err := readFrame(upstream)
			if err != nil {
				break
			}
			if target := client.Load(); target != nil {
				_, _ = local.WriteToUDPAddrPort(packet, *target)
			}
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(io.Discard, control)
		done <- struct{}{}
	}()
	<-done
}

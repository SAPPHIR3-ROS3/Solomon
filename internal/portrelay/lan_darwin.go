package portrelay

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"time"
)

const (
	lanCheck      = time.Second
	lanRetryCheck = 50 * time.Millisecond
	lanMaxErrors  = 20
)

type lanGuard struct {
	mu     sync.Mutex
	active bool
	closed bool
	held   map[netip.AddrPort]int
}

var lanAddresses = interfaceAddresses

func (s *Server) GuardLAN() error {
	if len(s.ports) == 0 {
		return nil
	}
	s.lan.mu.Lock()
	started := s.lan.active
	s.lan.active = true
	s.lan.mu.Unlock()
	if started {
		return nil
	}
	changes, err := privateSocket(syscall.AF_ROUTE, syscall.SOCK_RAW)
	if err != nil {
		return fmt.Errorf("watch the network addresses: %w", err)
	}
	addresses, err := lanAddresses()
	pending := false
	if err == nil {
		pending, err = s.holdLAN(addresses)
	}
	if err != nil {
		_ = syscall.Close(changes)
		return err
	}
	go s.watchLAN(changes, pending)
	return nil
}

func (s *Server) watchLAN(changes int, pending bool) {
	defer syscall.Close(changes)
	message := make([]byte, 4096)
	failures := 0
	for {
		wait := lanCheck
		if pending {
			wait = lanRetryCheck
		}
		timeout := syscall.NsecToTimeval(wait.Nanoseconds())
		if err := syscall.SetsockoptTimeval(changes, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &timeout); err != nil {
			time.Sleep(lanRetryCheck)
		}
		_, _ = syscall.Read(changes, message)
		select {
		case <-s.closed:
			if s.releaseLAN() {
				return
			}
		default:
		}
		addresses, err := lanAddresses()
		if err != nil {
			if failures++; failures < lanMaxErrors {
				pending = true
				continue
			}
		} else {
			failures = 0
			pending, err = s.holdLAN(addresses)
		}
		if err != nil {
			s.fail(err)
			pending = true
		}
	}
}

func (s *Server) holdLAN(addresses []netip.Addr) (pending bool, err error) {
	s.lan.mu.Lock()
	defer s.lan.mu.Unlock()
	if s.lan.closed {
		return false, nil
	}
	if s.lan.held == nil {
		s.lan.held = map[netip.AddrPort]int{}
	}
	for _, address := range addresses {
		for _, port := range s.ports {
			target := netip.AddrPortFrom(address, uint16(port.number))
			if _, ok := s.lan.held[target]; ok {
				continue
			}
			socket, err := occupy(target)
			if errors.Is(err, syscall.EADDRNOTAVAIL) {
				pending = true
				continue
			}
			if err != nil {
				return false, fmt.Errorf("port %d cannot be kept off the network address %s: %w", port.number, address, err)
			}
			s.lan.held[target] = socket
		}
	}
	return pending, nil
}

func (s *Server) fail(err error) {
	select {
	case s.broken <- err:
	default:
	}
}

func (s *Server) releaseLAN() bool {
	s.lan.mu.Lock()
	defer s.lan.mu.Unlock()
	if len(s.lan.held) > 0 && len(s.openPorts()) > 0 {
		return false
	}
	s.lan.closed = true
	for target, socket := range s.lan.held {
		_ = syscall.Close(socket)
		delete(s.lan.held, target)
	}
	return true
}

func occupy(target netip.AddrPort) (int, error) {
	address := target.Addr()
	family := syscall.AF_INET
	var bound syscall.Sockaddr = &syscall.SockaddrInet4{Port: int(target.Port()), Addr: [4]byte(address.AsSlice()[:4])}
	if address.Is6() {
		family = syscall.AF_INET6
		v6 := &syscall.SockaddrInet6{Port: int(target.Port()), Addr: address.As16()}
		if zone := address.Zone(); zone != "" {
			iface, err := net.InterfaceByName(zone)
			if err != nil {
				return 0, syscall.EADDRNOTAVAIL
			}
			v6.ZoneId = uint32(iface.Index)
		}
		bound = v6
	}
	socket, err := privateSocket(family, syscall.SOCK_STREAM)
	if err != nil {
		return 0, err
	}
	err = syscall.SetsockoptInt(socket, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	if err == nil && family == syscall.AF_INET6 {
		err = syscall.SetsockoptInt(socket, syscall.IPPROTO_IPV6, syscall.IPV6_V6ONLY, 1)
	}
	if err == nil {
		err = syscall.Bind(socket, bound)
	}
	if err != nil {
		_ = syscall.Close(socket)
		return 0, err
	}
	return socket, nil
}

func privateSocket(family, kind int) (int, error) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	socket, err := syscall.Socket(family, kind, 0)
	if err == nil {
		syscall.CloseOnExec(socket)
	}
	return socket, err
}

func interfaceAddresses() ([]netip.Addr, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var result []netip.Addr
	for _, iface := range interfaces {
		addresses, err := iface.Addrs()
		if err != nil {
			return nil, err
		}
		for _, entry := range addresses {
			network, ok := entry.(*net.IPNet)
			if !ok {
				continue
			}
			address, ok := netip.AddrFromSlice(network.IP)
			address = address.Unmap()
			if !ok || address.IsLoopback() || address.IsUnspecified() || address.IsMulticast() {
				continue
			}
			if address.IsLinkLocalUnicast() && address.Is6() {
				address = address.WithZone(iface.Name)
			}
			result = append(result, address)
		}
	}
	return result, nil
}

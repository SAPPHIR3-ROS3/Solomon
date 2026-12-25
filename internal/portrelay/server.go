package portrelay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
)

const (
	MaxPorts     = 8
	probeTimeout = 300 * time.Millisecond
	idleWait     = 10 * time.Second
)

var ErrClosed = errors.New("the process that opened the port ended")

type Server struct {
	dir       string
	ports     []*servedPort
	closed    chan struct{}
	closeOnce sync.Once
	broken    chan error
	lan       lanGuard
}

type servedPort struct {
	number  int
	clients net.Listener
	relays  net.Listener
	idle    chan net.Conn
	ready   chan struct{}
	done    <-chan struct{}

	mu       sync.Mutex
	isolated bool
	host     []net.Listener
	hostErr  error
	reported bool
}

func Open(ports []int) (_ *Server, err error) {
	if len(ports) > MaxPorts {
		return nil, fmt.Errorf("a command can open at most %d ports", MaxPorts)
	}
	for i, port := range ports {
		if port < 1 || port > 65535 {
			return nil, fmt.Errorf("invalid port %d", port)
		}
		if slices.Contains(ports[:i], port) {
			return nil, fmt.Errorf("port %d is listed twice", port)
		}
		if err := checkFree(port); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "sp-*")
	if err != nil {
		return nil, err
	}
	s := &Server{dir: dir, closed: make(chan struct{}), broken: make(chan error, 1)}
	defer func() {
		if err != nil {
			s.Close()
		}
	}()
	if s.dir, err = filepath.EvalSymlinks(dir); err != nil {
		s.dir = dir
		return nil, err
	}
	for _, name := range []string{"in", "out"} {
		if err := os.Mkdir(filepath.Join(s.dir, name), 0o700); err != nil {
			return nil, err
		}
	}
	for _, number := range ports {
		port := &servedPort{number: number, idle: make(chan net.Conn, 16), ready: make(chan struct{}), done: s.closed}
		if port.clients, err = net.Listen("unix", s.socket("in", number)); err != nil {
			return nil, err
		}
		s.ports = append(s.ports, port)
		if port.relays, err = net.Listen("unix", s.socket("out", number)); err != nil {
			return nil, err
		}
		go accept(port.clients, port.connect)
		go accept(port.relays, port.addRelay)
	}
	return s, nil
}

func checkFree(port int) error {
	for _, address := range loopback(port) {
		conn, err := probe(address)
		if err == nil {
			_ = conn.Close()
			return fmt.Errorf("port %d is already in use on this computer", port)
		}
	}
	listeners, err := listenLoopback(port)
	closeAll(listeners)
	return err
}

func listenLoopback(port int) ([]net.Listener, error) {
	var listeners []net.Listener
	for i, address := range loopback(port) {
		listener, err := net.Listen("tcp", address)
		if err == nil {
			listeners = append(listeners, listener)
		} else if i == 0 || portTaken(err) {
			closeAll(listeners)
			return nil, fmt.Errorf("port %d cannot be opened on localhost: %w", port, err)
		}
	}
	return listeners, nil
}

func closeAll(listeners []net.Listener) {
	for _, listener := range listeners {
		_ = listener.Close()
	}
}

func (s *Server) socket(side string, port int) string {
	return filepath.Join(s.dir, side, strconv.Itoa(port)+".sock")
}

func (s *Server) Routes() []Route {
	if s == nil {
		return nil
	}
	return s.routes("in")
}

func (s *Server) exports() []Route { return s.routes("out") }

func (s *Server) routes(side string) []Route {
	routes := make([]Route, 0, len(s.ports)+1)
	for _, port := range s.ports {
		port.mu.Lock()
		routes = append(routes, Route{Port: port.number, Socket: s.socket(side, port.number), Isolated: port.isolated})
		port.mu.Unlock()
	}
	return routes
}

func (s *Server) isolate() error {
	for _, port := range s.ports {
		port.mu.Lock()
		port.isolated = true
		port.mu.Unlock()
		if runtime.GOOS == "windows" {
			continue
		}
		listeners, err := listenLoopback(port.number)
		if err != nil {
			return err
		}
		port.listen(listeners)
	}
	return nil
}

func (s *Server) WaitReady(ctx context.Context) error {
	for _, port := range s.ports {
		if err := port.waitReady(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) Broken() <-chan error { return s.broken }

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		close(s.closed)
		for _, port := range s.ports {
			port.mu.Lock()
			listeners := append([]net.Listener{port.clients}, port.host...)
			port.mu.Unlock()
			if port.relays != nil {
				listeners = append(listeners, port.relays)
			}
			closeAll(listeners)
			port.drain()
		}
		s.releaseLAN()
		_ = os.RemoveAll(s.dir)
	})
}

func (s *Server) LeftOpen() []int {
	open := s.openPorts()
	for i := 0; i < 5 && len(open) > 0; i++ {
		time.Sleep(probeInterval)
		open = s.openPorts()
	}
	return open
}

func (s *Server) openPorts() []int {
	var open []int
	for _, port := range s.ports {
		if conn, _, err := dialLoopback(port.number); err == nil {
			_ = conn.Close()
			open = append(open, port.number)
		}
	}
	return open
}

func (p *servedPort) listen(listeners []net.Listener) {
	p.mu.Lock()
	defer p.mu.Unlock()
	select {
	case <-p.done:
		closeAll(listeners)
		return
	default:
	}
	p.host = append(p.host, listeners...)
	for _, listener := range listeners {
		go accept(listener, p.connect)
	}
}

func (p *servedPort) waitReady(ctx context.Context) error {
	p.mu.Lock()
	isolated := p.isolated
	p.mu.Unlock()
	if isolated {
		select {
		case <-p.ready:
			p.mu.Lock()
			defer p.mu.Unlock()
			return p.hostErr
		case <-p.done:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for {
		if conn, _, err := dialLoopback(p.number); err == nil {
			_ = conn.Close()
			return nil
		}
		select {
		case <-p.done:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(probeInterval):
		}
	}
}

func (p *servedPort) addRelay(relay net.Conn) {
	_ = relay.SetReadDeadline(time.Now().Add(dialTimeout))
	family := make([]byte, 1)
	if _, err := io.ReadFull(relay, family); err != nil {
		_ = relay.Close()
		return
	}
	_ = relay.SetReadDeadline(time.Time{})
	p.mu.Lock()
	first := !p.reported
	p.reported = true
	p.mu.Unlock()
	if first {
		if runtime.GOOS == "windows" {
			p.listenBeside(family[0])
		}
		close(p.ready)
	}
	select {
	case p.idle <- relay:
	case <-p.done:
		_ = relay.Close()
	}
	select {
	case <-p.done:
		p.drain()
	default:
	}
}

func (p *servedPort) listenBeside(family byte) {
	addresses := loopback(p.number)
	address := addresses[1]
	if family == familyV6 {
		address = addresses[0]
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		p.mu.Lock()
		p.hostErr = fmt.Errorf("the port is open in the sandbox, but Solomon cannot open it on localhost: %w", err)
		p.mu.Unlock()
		return
	}
	p.listen([]net.Listener{listener})
}

func (p *servedPort) drain() {
	for {
		select {
		case relay := <-p.idle:
			_ = relay.Close()
		default:
			return
		}
	}
}

func (p *servedPort) connect(client net.Conn) {
	defer client.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-p.done:
			_ = client.Close()
		case <-stop:
		}
	}()
	p.mu.Lock()
	isolated := p.isolated
	p.mu.Unlock()
	if !isolated {
		if upstream, _, err := dialLoopback(p.number); err == nil {
			pipe(client, upstream)
		}
		return
	}
	select {
	case <-p.ready:
	default:
		return
	}
	limit := time.NewTimer(idleWait)
	defer limit.Stop()
	for {
		select {
		case relay := <-p.idle:
			if _, err := relay.Write([]byte{1}); err != nil {
				_ = relay.Close()
				continue
			}
			pipe(client, relay)
			return
		case <-p.done:
			return
		case <-limit.C:
			return
		}
	}
}

func accept(listener net.Listener, serve func(net.Conn)) {
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go serve(conn)
	}
}

type halfCloser interface{ CloseWrite() error }

func pipe(a, b net.Conn) {
	done := make(chan struct{})
	forward := func(target, source net.Conn) {
		_, err := io.Copy(target, source)
		if half, ok := target.(halfCloser); ok && err == nil {
			_ = half.CloseWrite()
			return
		}
		_ = target.Close()
		_ = source.Close()
	}
	go func() {
		forward(a, b)
		close(done)
	}()
	forward(b, a)
	<-done
	_ = a.Close()
	_ = b.Close()
}

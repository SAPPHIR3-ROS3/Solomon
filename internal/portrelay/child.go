package portrelay

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

const (
	familyV4      = '4'
	familyV6      = '6'
	idleRelays    = 4
	probeInterval = 200 * time.Millisecond
)

var errSelfConnected = errors.New("the probe of a free port connected to itself")

func StartChild(value string) error {
	if value == "" {
		return nil
	}
	_ = os.Unsetenv(Env)
	var ports childPorts
	if err := json.Unmarshal([]byte(value), &ports); err != nil {
		return fmt.Errorf("read the ports of the sandbox: %w", err)
	}
	for _, route := range ports.Serve {
		go export(route)
	}
	for _, route := range ports.Reach {
		forward(route)
	}
	return nil
}

func dialLoopback(port int) (net.Conn, byte, error) {
	addresses := loopback(port)
	conn, err := probe(addresses[0])
	if err == nil {
		return conn, familyV4, nil
	}
	conn, err = probe(addresses[1])
	return conn, familyV6, err
}

func probe(address string) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", address, probeTimeout)
	if err == nil && conn.LocalAddr().String() == conn.RemoteAddr().String() {
		_ = conn.Close()
		return nil, errSelfConnected
	}
	return conn, err
}

func export(route Route) {
	var known atomic.Int32
	slots := make(chan struct{}, idleRelays)
	for {
		slots <- struct{}{}
		for known.Load() == 0 {
			local, family, err := dialLoopback(route.Port)
			if err == nil {
				_ = local.Close()
				known.Store(int32(family))
				break
			}
			time.Sleep(probeInterval)
		}
		family := byte(known.Load())
		relay, err := net.Dial("unix", route.Socket)
		if err != nil {
			<-slots
			time.Sleep(probeInterval)
			continue
		}
		go func() {
			start := []byte{family}
			_, err := relay.Write(start)
			if err == nil {
				_, err = io.ReadFull(relay, start)
			}
			<-slots
			if err != nil {
				_ = relay.Close()
				return
			}
			address := loopback(route.Port)[0]
			if family == familyV6 {
				address = loopback(route.Port)[1]
			}
			local, err := net.DialTimeout("tcp", address, dialTimeout)
			if err != nil {
				known.Store(0)
				_ = relay.Close()
				return
			}
			pipe(relay, local)
		}()
	}
}

func forward(route Route) {
	if runtime.GOOS == "windows" {
		conn, err := net.DialTimeout("unix", route.Socket, probeTimeout)
		if err != nil {
			return
		}
		_ = conn.Close()
	}
	for _, address := range loopback(route.Port) {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			continue
		}
		go accept(listener, func(client net.Conn) {
			upstream, err := net.DialTimeout("unix", route.Socket, dialTimeout)
			if err != nil {
				_ = client.Close()
				return
			}
			pipe(client, upstream)
		})
	}
}

func portTaken(err error) bool {
	text := err.Error()
	return strings.Contains(text, "address already in use") || strings.Contains(text, "Only one usage of each socket address") || strings.Contains(text, "forbidden by its access permissions")
}

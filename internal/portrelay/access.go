package portrelay

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

const Env = "SOLOMON_PORTS"

const dialTimeout = 5 * time.Second

type Route struct {
	Port     int    `json:"port"`
	Socket   string `json:"socket"`
	Isolated bool   `json:"-"`
}

type Access struct {
	Server *Server
	Routes []Route
}

type childPorts struct {
	Serve []Route `json:"serve,omitempty"`
	Reach []Route `json:"reach,omitempty"`
}

type accessKey struct{}

func With(ctx context.Context, access Access) context.Context {
	return context.WithValue(ctx, accessKey{}, access)
}

func From(ctx context.Context) Access {
	access, _ := ctx.Value(accessKey{}).(Access)
	return access
}

func (a Access) Active() bool { return a.Server != nil || len(a.Routes) > 0 }

func (a Access) Ports() []int {
	var ports []int
	for _, route := range a.all() {
		ports = append(ports, route.Port)
	}
	return ports
}

func (a Access) all() []Route {
	if a.Server == nil {
		return a.Routes
	}
	return append(a.Server.Routes(), a.Routes...)
}

func (a Access) Isolate() (string, []string, error) {
	if !a.Active() {
		return "", nil, nil
	}
	ports := childPorts{Reach: a.Routes}
	if runtime.GOOS == "windows" {
		ports.Reach = slices.DeleteFunc(slices.Clone(a.Routes), func(route Route) bool {
			return route.Isolated || listensEverywhere(route.Port)
		})
	}
	var dirs []string
	if a.Server != nil {
		if err := a.Server.isolate(); err != nil {
			return "", nil, err
		}
		ports.Serve = a.Server.exports()
	}
	for _, route := range append(slices.Clone(ports.Serve), ports.Reach...) {
		if dir := filepath.Dir(route.Socket); !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return "", nil, nil
	}
	data, err := json.Marshal(ports)
	return string(data), dirs, err
}

func (a Access) Dialer(host string, port int) func(context.Context, string, string) (net.Conn, error) {
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil
	}
	for _, route := range a.all() {
		if route.Port == port {
			return func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "unix", route.Socket)
			}
		}
	}
	return nil
}

func listensEverywhere(port int) bool {
	conn, err := probe(fmt.Sprintf("127.0.0.2:%d", port))
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func loopback(port int) []string {
	return []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("[::1]:%d", port)}
}

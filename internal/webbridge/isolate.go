package webbridge

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

type namespace int

const (
	namespaceShell namespace = iota
	namespaceBrowser
)

type cleanups []func()

func (c *cleanups) add(cleanup func()) {
	*c = append(*c, cleanup)
}

func (c cleanups) run() {
	for i := len(c) - 1; i >= 0; i-- {
		c[i]()
	}
}

func (c cleanups) once() func() {
	return sync.OnceFunc(c.run)
}

func Isolate(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	if !webaccess.Managed(ctx) {
		return func() {}, nil
	}
	if DirectApproved(ctx) && runtime.GOOS != "windows" {
		return func() {}, nil
	}
	var stack cleanups
	fail := func(err error) (func(), error) { stack.run(); return nil, err }
	if runtime.GOOS == "linux" {
		executable, err := childproc.Executable()
		if err != nil {
			return nil, err
		}
		cmd.Args = append([]string{executable, "web-proxy-child", cmd.Path}, cmd.Args[1:]...)
		cmd.Path = executable
		socket, closeIsolation, err := startIsolated(cmd, func() context.Context { return ctx }, namespaceShell)
		if err != nil {
			return nil, err
		}
		stack.add(closeIsolation)
		cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
		ports, _, err := portrelay.From(ctx).Isolate()
		if err != nil {
			return fail(err)
		}
		if ports != "" {
			cmd.Env = append(cmd.Env, portrelay.Env+"="+ports)
		}
		closeProxy, err := ConfigureSandboxProxy(ctx, cmd, socket)
		if err != nil {
			return fail(err)
		}
		stack.add(closeProxy)
		return stack.once(), nil
	}
	addr, ca, closeProxy, err := startLoopbackProxy(ctx)
	if err != nil {
		return nil, err
	}
	stack.add(closeProxy)
	configureProxyEnv(cmd, "http://"+addr, ca)
	closeForwarding, err := startLoopbackForwarding(ctx, cmd, "", true)
	if err != nil {
		return fail(err)
	}
	stack.add(closeForwarding)
	if runtime.GOOS == "darwin" {
		cmd.Env = setEnvVar(cmd.Env, "GIT_SSL_NO_VERIFY", "true")
		cmd.Env = setEnvVar(cmd.Env, DarwinProxyEnv, addr)
		socket, closeIsolation, err := startIsolated(cmd, func() context.Context { return ctx }, namespaceShell)
		if err != nil {
			return fail(err)
		}
		stack.add(closeIsolation)
		cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
		return stack.once(), nil
	}
	socket, closeGateway, err := Gateway(ctx)
	if err != nil {
		return fail(err)
	}
	stack.add(closeGateway)
	cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
	closeFilter, err := applyWFP(ctx, cmd)
	if err != nil {
		return fail(err)
	}
	stack.add(closeFilter)
	return stack.once(), nil
}

func configureDarwinSandboxProxy(ctx context.Context, cmd *exec.Cmd, gatewaySocket string) (func(), error) {
	addr, ca, closeProxy, err := startLoopbackProxy(ctx)
	if err != nil {
		return nil, err
	}
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	configureProxyEnv(cmd, "http://"+addr, ca)
	cmd.Env = setEnvVar(cmd.Env, "GIT_SSL_NO_VERIFY", "true")
	cmd.Env = setEnvVar(cmd.Env, DarwinProxyEnv, addr)
	closeForwarding, err := startLoopbackForwarding(ctx, cmd, filepath.Dir(gatewaySocket), false)
	if err != nil {
		closeProxy()
		return nil, err
	}
	return func() { closeForwarding(); closeProxy() }, nil
}

func startLoopbackProxy(ctx context.Context) (string, *proxyCA, func(), error) {
	ca, err := createProxyCA("")
	if err != nil {
		return "", nil, nil, fmt.Errorf("initialize managed web proxy CA: %w", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
		return "", nil, nil, fmt.Errorf("start managed web proxy: %w", err)
	}
	policy, cancel := context.WithCancel(ctx)
	server := &http.Server{Handler: &interceptProxy{policy: policy, ca: ca}}
	go func() { _ = server.Serve(listener) }()
	return listener.Addr().String(), ca, func() {
		cancel()
		_ = server.Close()
		_ = listener.Close()
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
	}, nil
}

func startLoopbackForwarding(ctx context.Context, cmd *exec.Cmd, parent string, prependPath bool) (func(), error) {
	server, err := tunnel.StartLoopback(ctx)
	if err != nil {
		return nil, err
	}
	closeEnv, err := configureForwarding(cmd, server.Addr(), server.UDPAddr(), parent, prependPath)
	if err != nil {
		server.Close()
		return nil, err
	}
	return func() { closeEnv(); server.Close() }, nil
}

func startIsolated(cmd *exec.Cmd, policy func() context.Context, mode namespace) (string, func(), error) {
	socket, close, err := startUnix(policy)
	if err != nil {
		return "", nil, err
	}
	var ports portrelay.Access
	if mode == namespaceShell {
		ports = portrelay.From(policy())
	}
	if err := isolateNetwork(cmd, socket, mode, ports); err != nil {
		close()
		return "", nil, err
	}
	return socket, close, nil
}

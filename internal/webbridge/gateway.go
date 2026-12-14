package webbridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const socketEnv = "SOLOMON_WEB_SOCKET"
const DarwinProxyEnv = "SOLOMON_DARWIN_PROXY"

func configureDarwinSandboxProxy(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	addr, ca, cleanup, err := startDarwinLoopbackProxy(ctx)
	if err != nil {
		return nil, err
	}
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	configureProxyEnv(cmd, "http://"+addr, ca)
	cmd.Env = setEnvVar(cmd.Env, "GIT_SSL_NO_VERIFY", "true")
	cmd.Env = setEnvVar(cmd.Env, DarwinProxyEnv, addr)
	return cleanup, nil
}

func startDarwinLoopbackProxy(ctx context.Context) (string, *proxyCA, func(), error) {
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

func StartBrowser(policy func() context.Context) (string, string, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", nil, err
	}
	token := rand.Text()
	close := serve(listener, policy, token)
	return "http://" + listener.Addr().String() + "/request", token, close, nil
}

func AttachBrowser(cmd *exec.Cmd, policy func() context.Context) ([]string, func(), error) {
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		socket, close, err := startIsolated(cmd, policy, true)
		if err != nil {
			return nil, nil, err
		}
		return []string{"SOLOMON_BROWSER_WEB_SOCKET=" + socket}, close, nil
	}
	endpoint, token, close, err := StartBrowser(policy)
	if err != nil {
		return nil, nil, err
	}
	return []string{"SOLOMON_BROWSER_WEB_GATEWAY=" + endpoint, "SOLOMON_BROWSER_WEB_TOKEN=" + token}, close, nil
}

func serve(listener net.Listener, policy func() context.Context, token string) func() {
	lifetime, cancel := context.WithCancel(context.Background())
	server := &http.Server{Handler: handler(lifetime, policy, token), MaxHeaderBytes: 32 << 10}
	go func() { _ = server.Serve(listener) }()
	return func() { cancel(); _ = server.Close(); _ = listener.Close() }
}

func Isolate(ctx context.Context, cmd *exec.Cmd) (func(), error) {
	if !webaccess.Managed(ctx) {
		return func() {}, nil
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		socket, closeGateway, err := Gateway(ctx)
		if err != nil {
			return nil, err
		}
		cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
		closeProxy, err := isolateProxy(ctx, cmd)
		if err != nil {
			closeGateway()
			return nil, err
		}
		return func() { closeProxy(); closeGateway() }, nil
	}
	if runtime.GOOS == "darwin" {
		addr, ca, closeProxy, err := startDarwinLoopbackProxy(ctx)
		if err != nil {
			return nil, err
		}
		cmd.Env = append(cmd.Environ(), DarwinProxyEnv+"="+addr)
		socket, closeIsolation, err := startIsolated(cmd, func() context.Context { return ctx }, false)
		if err != nil {
			closeProxy()
			return nil, err
		}
		cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
		configureProxyEnv(cmd, "http://"+addr, ca)
		cmd.Env = setEnvVar(cmd.Env, "GIT_SSL_NO_VERIFY", "true")
		return func() { closeProxy(); closeIsolation() }, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd.Args = append([]string{executable, "web-proxy-child", cmd.Path}, cmd.Args[1:]...)
	cmd.Path = executable
	socket, close, err := startIsolated(cmd, func() context.Context { return ctx }, true)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(cmd.Environ(), socketEnv+"="+socket)
	closeProxy, err := ConfigureSandboxProxy(ctx, cmd, socket)
	if err != nil {
		close()
		return nil, err
	}
	return func() { closeProxy(); close() }, nil
}

func startIsolated(cmd *exec.Cmd, policy func() context.Context, browser bool) (string, func(), error) {
	socket, close, err := startUnix(policy)
	if err != nil {
		return "", nil, err
	}
	if err := isolateNetwork(cmd, socket, browser); err != nil {
		close()
		return "", nil, err
	}
	return socket, close, nil
}

func startUnix(policy func() context.Context) (string, func(), error) {
	dir, err := os.MkdirTemp("", "sw-*")
	if err != nil {
		return "", nil, err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	dir = resolved
	socket := filepath.Join(dir, "request.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	close := serve(listener, policy, "")
	return socket, func() { close(); _ = os.RemoveAll(dir) }, nil
}

func RunRequest(ctx context.Context, args []string, out io.Writer) error {
	options := flag.NewFlagSet("web-request", flag.ContinueOnError)
	options.SetOutput(io.Discard)
	method := options.String("method", http.MethodGet, "HTTP method")
	bodyPath := options.String("data-file", "", "request body file")
	if err := options.Parse(args); err != nil {
		return err
	}
	if options.NArg() != 1 {
		return fmt.Errorf("usage: solomon web-request [-method METHOD] [-data-file FILE] <HTTP(S) URL>")
	}
	target := options.Arg(0)
	if err := validateURL(target); err != nil {
		return err
	}
	socket := os.Getenv(socketEnv)
	if socket == "" {
		return fmt.Errorf("web-request requires a Solomon-managed process")
	}
	input := Request{Request: webaccess.Request{URL: target, Method: *method}, Follow: true}
	if *bodyPath != "" {
		file, err := os.Open(*bodyPath)
		if err != nil {
			return err
		}
		defer file.Close()
		input.Body, err = io.ReadAll(io.LimitReader(file, maxBody+1))
		if err != nil {
			return err
		}
		if len(input.Body) > maxBody {
			return fmt.Errorf("Web request body exceeds %d bytes", maxBody)
		}
	}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://unix/request", bytes.NewReader(data))
	if err != nil {
		return err
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var result Response
	if err := json.NewDecoder(io.LimitReader(response.Body, 2*maxBody)).Decode(&result); err != nil {
		return err
	}
	if result.Error != "" {
		return fmt.Errorf("%s", strings.TrimSpace(result.Error))
	}
	if result.Status < 200 || result.Status >= 300 {
		return fmt.Errorf("HTTP %d", result.Status)
	}
	_, err = out.Write(result.Body)
	return err
}

func Gateway(ctx context.Context) (string, func(), error) {
	if !webaccess.Managed(ctx) {
		return "", func() {}, nil
	}
	return startUnix(func() context.Context { return ctx })
}

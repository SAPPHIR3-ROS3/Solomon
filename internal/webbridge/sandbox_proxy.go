package webbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

const relayPasswordEnv = "SOLOMON_WEB_RELAY_PASSWORD"

func ProxySocketPath(gatewaySocket string) string {
	return filepath.Join(filepath.Dir(gatewaySocket), "proxy.sock")
}

func ConfigureSandboxProxy(ctx context.Context, cmd *exec.Cmd, gatewaySocket string) (func(), error) {
	if runtime.GOOS == "darwin" {
		return configureDarwinSandboxProxy(ctx, cmd, gatewaySocket)
	}
	ca, err := createProxyCA(filepath.Dir(gatewaySocket))
	if err != nil {
		return nil, fmt.Errorf("create sandbox proxy CA: %w", err)
	}
	listener, err := net.Listen("unix", ProxySocketPath(gatewaySocket))
	if err != nil {
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
		return nil, fmt.Errorf("start sandbox Web proxy: %w", err)
	}
	policy, cancel := context.WithCancel(ctx)
	proxy := &interceptProxy{policy: policy, ca: ca}
	password := rand.Text()
	expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("solomon:"+password))
	server := &http.Server{
		ReadHeaderTimeout: 15 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Proxy-Authorization")), []byte(expected)) != 1 {
				w.Header().Set("Proxy-Authenticate", "Basic")
				http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
				return
			}
			r.Header.Del("Proxy-Authorization")
			proxy.ServeHTTP(w, r)
		}),
	}
	go func() { _ = server.Serve(listener) }()
	forwarding, err := tunnel.StartUnix(policy, tunnel.SocketPath(gatewaySocket))
	if err != nil {
		cancel()
		_ = server.Close()
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
		return nil, err
	}
	cmd.Env = setEnvVar(cmd.Environ(), relayPasswordEnv, password)
	cmd.Env = setEnvVar(cmd.Env, "SSL_CERT_FILE", ca.bundlePath)
	cmd.Env = setEnvVar(cmd.Env, "GIT_SSL_CAINFO", ca.bundlePath)
	cmd.Env = setEnvVar(cmd.Env, "NODE_EXTRA_CA_CERTS", ca.certPath)
	if ca.curlHome != "" {
		cmd.Env = setEnvVar(cmd.Env, "CURL_HOME", ca.curlHome)
	}
	return func() {
		forwarding.Close()
		cancel()
		_ = server.Close()
		_ = listener.Close()
		_ = os.Remove(listener.Addr().String())
		_ = os.RemoveAll(filepath.Dir(ca.certPath))
	}, nil
}

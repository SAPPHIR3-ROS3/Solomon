package cursor

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

var (
	mu      sync.Mutex
	running *processState
)

const sidecarProxyObsEnabled = true

type processState struct {
	cmd                      *exec.Cmd
	port                     int
	dir                      string
	apiKey                   string
	cwd                      string
	allowCursorInternalTools bool
	proxyObservability       bool
	logFile                  io.WriteCloser
}

type Manager struct {
	Port int
}

// EnsureThroughDaemon starts the sidecar in the daemon when this process
// holds only a vault placeholder for the key. Set outside the daemon.
var EnsureThroughDaemon func(ctx context.Context, cwd string, internalTools bool) (string, error)

func DefaultManager() *Manager {
	return &Manager{Port: DefaultPort}
}

func (m *Manager) Ensure(ctx context.Context, apiKey, cwd string, allowCursorInternalTools bool, out BootstrapIO) (baseURL string, err error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return "", fmt.Errorf("missing Cursor API key")
	}
	if vault.IsPlaceholder(apiKey) {
		// The key is in the vault: only the daemon can hand it to the sidecar.
		if EnsureThroughDaemon == nil {
			return "", fmt.Errorf("the Cursor API key is in the vault; start the Solomon daemon")
		}
		return EnsureThroughDaemon(ctx, sidecarCWD(cwd), allowCursorInternalTools)
	}
	dir, err := ResolveInstallDir()
	if err != nil {
		return "", err
	}
	if !InstallDirReady(dir) {
		if err := Bootstrap(out, dir); err != nil {
			return "", err
		}
	} else if _, err := os.Stat(filepath.Join(NodeModulesDir(dir), "@cursor", "sdk")); err != nil {
		if err := Bootstrap(out, dir); err != nil {
			return "", err
		}
	}
	port := m.Port
	if port <= 0 {
		port = DefaultPort
	}
	cwd = sidecarCWD(cwd)
	expected, err := expectedHealth(dir, cwd, allowCursorInternalTools)
	if err != nil {
		return "", err
	}
	cwd = expected.CWD
	mu.Lock()
	defer mu.Unlock()
	if running != nil && running.port == port {
		if err := verifySidecar(ctx, port, expected, apiKey); err == nil {
			return DefaultBaseURL(port), nil
		}
		if running.cmd == nil {
			running = nil
		} else {
			stopLocked()
		}
	} else if running != nil {
		stopLocked()
	}
	if healthOK(ctx, port) {
		if err := verifySidecar(ctx, port, expected, apiKey); err != nil {
			return "", fmt.Errorf("cursor listener on port %d cannot be reused: %w; stop the external listener explicitly", port, err)
		}
		running = &processState{port: port, dir: dir, apiKey: apiKey, cwd: cwd, allowCursorInternalTools: allowCursorInternalTools, proxyObservability: sidecarProxyObsEnabled}
		return DefaultBaseURL(port), nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := startLocked(dir, apiKey, cwd, allowCursorInternalTools, port); err != nil {
		return "", err
	}
	if err := waitVerifiedHealth(ctx, port, expected, apiKey, 45*time.Second); err != nil {
		stopLocked()
		return "", fmt.Errorf("cursor API proxy failed compatibility check on port %d: %w", port, err)
	}
	return DefaultBaseURL(port), nil
}

func (m *Manager) Stop() {
	mu.Lock()
	defer mu.Unlock()
	stopLocked()
}

type ProxyStatus struct {
	Port       int
	BaseURL    string
	InstallDir string
	Managed    bool
	Healthy    bool
}

func (m *Manager) ProxyStatus(ctx context.Context) ProxyStatus {
	port := m.Port
	if port <= 0 {
		port = DefaultPort
	}
	dir, _ := ResolveInstallDir()
	st := ProxyStatus{
		Port:       port,
		BaseURL:    DefaultBaseURL(port),
		InstallDir: dir,
		Healthy:    healthOK(ctx, port),
	}
	mu.Lock()
	st.Managed = running != nil && running.port == port && processAlive(running)
	mu.Unlock()
	return st
}

func nodeExecutable() (string, error) {
	if p := strings.TrimSpace(os.Getenv("SOLOMON_NODE")); p != "" {
		return p, nil
	}
	p, err := exec.LookPath("node")
	if err != nil {
		return "", err
	}
	return preferNodeExe(p), nil
}

func preferNodeExe(p string) string {
	low := strings.ToLower(p)
	if !strings.HasSuffix(low, ".cmd") && !strings.HasSuffix(low, ".bat") {
		return p
	}
	exe := p[:len(p)-4] + ".exe"
	if st, err := os.Stat(exe); err == nil && !st.IsDir() {
		return exe
	}
	return p
}

func sidecarLogFile() (io.WriteCloser, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return nil, err
	}
	return logging.OpenProcessLog(home, "cursor-sidecar")
}

func startLocked(dir, apiKey, cwd string, allowCursorInternalTools bool, port int) error {
	stopLocked()
	node, err := nodeExecutable()
	if err != nil {
		return err
	}
	entry := EntryScript(dir)
	cmd := childproc.Command(node, entry)
	cmd.Dir = dir
	env := []string{
		"CURSOR_API_KEY=" + apiKey,
		fmt.Sprintf("CURSOR_API_PORT=%d", port),
		"CURSOR_API_CWD=" + cwd,
		fmt.Sprintf("CURSOR_API_ALLOW_INTERNAL_TOOLS=%t", allowCursorInternalTools),
	}
	if sidecarProxyObsEnabled {
		env = append(env, "CURSOR_API_PROXY_OBS=1")
	}
	cmd.Env = append(os.Environ(), env...)
	configureSidecarProcess(cmd)
	var logFile io.WriteCloser
	if f, err := sidecarLogFile(); err == nil {
		logFile = f
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	} else {
		logging.Diagnostic("Cursor sidecar log unavailable", map[string]any{"error": err.Error()})
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return fmt.Errorf("start cursor proxy: %w", err)
	}
	running = &processState{cmd: cmd, port: port, dir: dir, apiKey: apiKey, cwd: cwd, allowCursorInternalTools: allowCursorInternalTools, proxyObservability: sidecarProxyObsEnabled, logFile: logFile}
	go watchSidecarProcess(cmd, dir, apiKey, cwd, allowCursorInternalTools, port)
	return nil
}

func watchSidecarProcess(cmd *exec.Cmd, dir, apiKey, cwd string, allowCursorInternalTools bool, port int) {
	started := time.Now()
	err := cmd.Wait()
	logging.ProcessFinished(context.Background(), cmd, "cursor.sidecar.wait", started, err)
	mu.Lock()
	shouldRestart := running != nil && running.cmd == cmd
	if shouldRestart {
		stopLocked()
	}
	mu.Unlock()
	if !shouldRestart {
		return
	}
	logging.Log(logging.WARNING_LOG_LEVEL, "cursor API sidecar exited; restarting", logging.LogOptions{Params: map[string]any{"port": port}})
	time.Sleep(300 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if running != nil {
		return
	}
	if err := startLocked(dir, apiKey, cwd, allowCursorInternalTools, port); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "cursor API sidecar restart failed", logging.LogOptions{Params: map[string]any{"err": err.Error(), "port": port}})
	}
}

func stopLocked() {
	if running == nil {
		return
	}
	ps := running
	running = nil
	if ps.cmd != nil && ps.cmd.Process != nil && ps.cmd.ProcessState == nil {
		logging.ProcessTermination(ps.cmd.Process.Pid, "cursor.sidecar", "sidecar_stop")
		_ = ps.cmd.Process.Kill()
	}
	if ps.logFile != nil {
		_ = ps.logFile.Close()
	}
}

func processAlive(ps *processState) bool {
	if ps == nil || ps.cmd == nil || ps.cmd.Process == nil {
		return false
	}
	return ps.cmd.ProcessState == nil
}

func healthOK(ctx context.Context, port int) bool {
	u := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return false
	}
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

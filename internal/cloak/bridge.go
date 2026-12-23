package cloak

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/musl"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

type browserPolicy struct{ ctx context.Context }

func (c *Client) EnforcesWebPolicy() bool { return c.webPolicy }

func (c *Client) SetRunWebPolicy(ctx context.Context) { c.webRun.Store(&browserPolicy{ctx}) }

func (c *Client) closeWebGateway() {
	if c.closeGateway != nil {
		c.closeGateway()
		c.closeGateway = nil
	}
}

func (c *Client) startLocked(ctx context.Context) error {
	if c.cmd != nil {
		return nil
	}
	if c.obscuraPath != "" && !c.webPolicy {
		managed, err := startObscura(ctx, c.obscuraPath, c.childEnvironment(), c.stderr)
		if err == nil {
			c.managed = managed
		} else if ctx.Err() != nil {
			return ctx.Err()
		} else {
			logging.Log(logging.WARNING_LOG_LEVEL, "Obscura startup failed, using CloakBrowser", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
	}
	defer func() {
		if c.cmd == nil {
			c.stopObscuraLocked()
			c.closeWebGateway()
		}
	}()
	cmd := childproc.Command(c.nodePath, c.bridgePath)
	cmd.Dir = c.installDir
	cmd.Env = c.childEnvironment()
	if c.webPolicy {
		gatewayEnv, close, err := webbridge.AttachBrowser(cmd, func() context.Context {
			if current := c.webContext.Load(); current != nil {
				return current.ctx
			}
			if run := c.webRun.Load(); run != nil {
				return run.ctx
			}
			return nil
		})
		if err != nil {
			return err
		}
		c.closeGateway = close
		cmd.Env = append(cmd.Env, gatewayEnv...)
	}
	configureCloakProcess(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("create Cloak bridge stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return fmt.Errorf("create Cloak bridge stdout: %w", err)
	}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return fmt.Errorf("start Cloak bridge: %w", err)
	}
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = stdout
	c.processErr = nil
	go c.waitProcess(cmd)
	return nil
}

func (c *Client) waitProcess(cmd *exec.Cmd) {
	started := time.Now()
	err := cmd.Wait()
	logging.ProcessFinished(context.Background(), cmd, "cloak.bridge.wait", started, err)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cmd != cmd {
		return
	}
	c.processErr = err
	c.closeWebGateway()
	c.stopObscuraLocked()
	c.cmd = nil
	c.stdin = nil
	c.stdout = nil
}

func (c *Client) stopLocked() {
	c.closeWebGateway()
	c.stopObscuraLocked()
	cmd := c.cmd
	stdin := c.stdin
	stdout := c.stdout
	c.cmd = nil
	c.stdin = nil
	c.stdout = nil
	if stdin != nil {
		_ = stdin.Close()
	}
	if stdout != nil {
		_ = stdout.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (c *Client) childEnvironment() []string {
	allowedExact := map[string]bool{
		"PATH": true, "HOME": true, "USER": true, "LOGNAME": true,
		"TMPDIR": true, "TMP": true, "TEMP": true, "LANG": true,
		"USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true,
		"APPDATA": true, "LOCALAPPDATA": true, "SYSTEMROOT": true, "SystemRoot": true,
		"ComSpec": true, "PATHEXT": true, "ProgramFiles": true,
		"ProgramFiles(x86)": true,
		"DISPLAY":           true, "WAYLAND_DISPLAY": true, "HTTP_PROXY": true,
		"HTTPS_PROXY": true, "ALL_PROXY": true, "NO_PROXY": true,
		"SSL_CERT_FILE": true, "SSL_CERT_DIR": true,
	}
	env := make([]string, 0)
	for _, item := range os.Environ() {
		name, _, ok := strings.Cut(item, "=")
		if !ok || name == "CLOAKBROWSER_LICENSE_KEY" {
			continue
		}
		if allowedExact[name] || strings.HasPrefix(name, "LC_") || strings.HasPrefix(name, "XDG_") {
			env = append(env, item)
		}
	}
	env = append(env,
		"CLOAKBROWSER_CACHE_DIR="+c.cacheDir,
		"CLOAKBROWSER_AUTO_UPDATE=false",
	)
	// CloakBrowser is built for glibc: on musl its wrapper drives the Chromium
	// of the system.
	if musl.System() {
		if chromium, err := exec.LookPath("chromium"); err == nil {
			env = append(env, "CLOAKBROWSER_BINARY_PATH="+chromium)
		}
	}
	if c.webPolicy && c.obscuraPath != "" && c.managed == nil && c.cdpURL == "" {
		env = append(env, "SOLOMON_OBSCURA_BIN="+c.obscuraPath)
	}
	if c.managed != nil {
		return append(env, "SOLOMON_OBSCURA_CDP_URL="+c.managed.endpoint, "OBSCURA_CDP_TOKEN="+c.managed.token)
	}
	if c.cdpURL != "" {
		env = append(env, "SOLOMON_OBSCURA_CDP_URL="+c.cdpURL)
		if token := os.Getenv("OBSCURA_CDP_TOKEN"); token != "" {
			env = append(env, "OBSCURA_CDP_TOKEN="+token)
		}
	}
	return env
}

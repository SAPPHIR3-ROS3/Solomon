package isolation

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Backend struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type shellPathsKey struct{}

func CheckShellHostAccess(ctx context.Context) error {
	return nil
}

// PrepareShell gives Windows AppContainer commands a workspace and any
// additional paths declared for this command instead of opening broad roots.
func PrepareShell(ctx context.Context, cmd *exec.Cmd, host bool, paths []string) (func(), error) {
	if runtime.GOOS == "windows" {
		if len(paths) > 0 {
			policy, managed := usage.FromContext(ctx)
			if host || !managed || (policy.Backend != "" && policy.Backend != "internal") {
				return nil, fmt.Errorf("Windows shell filePaths require the managed Internal sandbox")
			}
		}
		ctx = context.WithValue(ctx, shellPathsKey{}, paths)
		windowsPowerShellModulePath(cmd)
		if webaccess.Managed(ctx) {
			windowsPowerShellProxy(cmd)
		}
	}
	return Prepare(ctx, cmd, host)
}

// windowsPowerShellModulePath removes PowerShell 7 module directories from the
// environment of Windows PowerShell 5.1. When Solomon starts from pwsh they are
// inherited first in PSModulePath, and 5.1 then loads the 7.x builds of its
// own modules and loses cmdlets such as Get-FileHash and Get-Acl.
func windowsPowerShellModulePath(cmd *exec.Cmd) {
	if !strings.EqualFold(filepath.Base(cmd.Path), "powershell.exe") {
		return
	}
	env := cmd.Environ()
	for i, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || !strings.EqualFold(name, "PSModulePath") {
			continue
		}
		var kept []string
		for _, dir := range filepath.SplitList(value) {
			lower := strings.ToLower(filepath.Clean(dir))
			if strings.Contains(lower, `\powershell\`) {
				continue
			}
			kept = append(kept, dir)
		}
		env[i] = name + "=" + strings.Join(kept, string(filepath.ListSeparator))
	}
	cmd.Env = env
}

// windowsPowerShellProxy makes Windows PowerShell 5.1 use the managed proxy. Its
// .NET Framework reads the proxy from the Windows settings and ignores
// HTTPS_PROXY, so Invoke-WebRequest would connect directly and be blocked.
func windowsPowerShellProxy(cmd *exec.Cmd) {
	if !strings.EqualFold(filepath.Base(cmd.Path), "powershell.exe") {
		return
	}
	for i := 1; i < len(cmd.Args)-1; i++ {
		if strings.EqualFold(cmd.Args[i], "-Command") {
			cmd.Args[i+1] = withPowerShellProxy(cmd.Args[i+1])
			return
		}
	}
}

const powerShellProxy = `& { if ($env:HTTPS_PROXY) { $u = [Uri]$env:HTTPS_PROXY; ` +
	`$p = New-Object Net.WebProxy ($u.Scheme + '://' + $u.Authority); ` +
	`if ($u.UserInfo) { $n, $s = $u.UserInfo.Split([char]':', 2); ` +
	`$p.Credentials = New-Object Net.NetworkCredential ([Uri]::UnescapeDataString($n), [Uri]::UnescapeDataString([string]$s)) }; ` +
	`[Net.WebRequest]::DefaultWebProxy = $p } }; `

var (
	powerShellHeader = regexp.MustCompile(`(?i)^(?:\s*(?:#[^\n]*|using\s[^\n;]*)(?:[\n;]|$))*`)
	powerShellParam  = regexp.MustCompile(`(?i)^\s*(?:\[[^\n]*\]\s*)*param\s*\(`)
)

// withPowerShellProxy puts the proxy setup before script, after the using
// statements that must come first. A param block must come first too and leaves
// no place for it.
func withPowerShellProxy(script string) string {
	at := len(powerShellHeader.FindString(script))
	if at == len(script) || powerShellParam.MatchString(script[at:]) {
		return script
	}
	return script[:at] + powerShellProxy + script[at:]
}

func Available(ctx context.Context) []Backend {
	result := []Backend{{Name: "internal"}, {Name: "docker"}, {Name: "podman"}}
	var group sync.WaitGroup
	group.Go(func() { result[0].Available = InternalAvailable() })
	for index := range result[1:] {
		item := &result[index+1]
		group.Go(func() {
			probe, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if _, err := childproc.CommandContext(probe, item.Name, "info").Output(); err != nil {
				item.Reason = "Runtime is not installed or its service is unavailable"
				return
			}
			item.Available = true
		})
	}
	group.Wait()
	return result
}

func Prepare(ctx context.Context, cmd *exec.Cmd, host bool, environment ...map[string]string) (func(), error) {
	policy, managed := usage.FromContext(ctx)
	if !managed {
		return webbridge.Isolate(ctx, cmd)
	}
	if len(environment) > 0 {
		policy.Environment = environment[0]
	}
	if policy.Level == "read-only" {
		return nil, fmt.Errorf("Usage read only blocks command execution")
	}
	if host && policy.Level == "ask" {
		return nil, fmt.Errorf("Usage Ask first permits execution only inside the sandbox")
	}
	requested, _ := ctx.Value(shellPathsKey{}).([]string)
	if host || (policy.Level == "full" && len(requested) == 0) {
		if err := CheckShellHostAccess(ctx); err != nil {
			return nil, err
		}
		if value := policy.Environment["NO_COLOR"]; value != "" {
			cmd.Env = append(cmd.Environ(), "NO_COLOR="+value)
		}
		applyGitIdentityToCommand(cmd)
		return webbridge.Isolate(ctx, cmd)
	}
	hostEnv, err := hostEnvironment(policy)
	if err != nil {
		return nil, err
	}
	policy.Environment = hostEnv
	socket, close, err := webbridge.Gateway(ctx)
	if err != nil {
		return nil, err
	}
	if socket != "" {
		cmd.Env = append(cmd.Environ(), "SOLOMON_WEB_SOCKET="+socket)
	}
	if socket != "" && (runtime.GOOS == "linux" || (runtime.GOOS == "darwin" && (policy.Backend == "" || policy.Backend == "internal"))) {
		proxyEnv := &exec.Cmd{Env: []string{}}
		for key, value := range policy.Environment {
			proxyEnv.Env = append(proxyEnv.Env, key+"="+value)
		}
		closeProxy, err := webbridge.ConfigureSandboxProxy(ctx, proxyEnv, socket)
		if err != nil {
			close()
			return nil, err
		}
		closeGateway := close
		close = func() { closeProxy(); closeGateway() }
		policy.Environment = make(map[string]string, len(proxyEnv.Env))
		for _, entry := range proxyEnv.Env {
			key, value, _ := strings.Cut(entry, "=")
			policy.Environment[key] = value
		}
	}
	closeIdentity := applyGitIdentityToPolicy(&policy, cmd.Dir)
	closeNetwork := close
	close = func() { closeIdentity(); closeNetwork() }
	var closeInternal func()
	switch policy.Backend {
	case "", "internal":
		closeInternal, err = internal(ctx, cmd, policy, socket)
	case "docker", "podman":
		err = container(ctx, cmd, policy, socket)
	default:
		err = fmt.Errorf("unknown isolation backend %q", policy.Backend)
	}
	if err != nil {
		close()
		return nil, err
	}
	if policy.Backend == "docker" || policy.Backend == "podman" {
		return func() {
			if cmd.Cancel != nil {
				_ = cmd.Cancel()
			}
			close()
		}, nil
	}
	return func() {
		if closeInternal != nil {
			closeInternal()
		}
		close()
	}, nil
}

func allowedRoots(policy usage.Policy) ([]string, error) {
	roots := []string{}
	switch policy.Files {
	case "system":
		roots = append(roots, string(filepath.Separator))
	case "user":
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		roots = append(roots, home, policy.Root)
	case "", "workspace":
		roots = append(roots, policy.Root)
	case "none":
	default:
		return nil, fmt.Errorf("invalid Files policy %q", policy.Files)
	}
	var result []string
	for _, path := range roots {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, err
		}
		abs, err := filepath.Abs(real)
		if err != nil {
			return nil, err
		}
		result = append(result, abs)
	}
	if policy.Files == "none" {
		return result, nil
	}
	return withGitDirectory(result, policy.Root), nil
}

func hiddenRoots() []string {
	var result []string
	if home, err := paths.SolomonHome(); err == nil {
		result = append(result, home)
	}

	if home, err := os.UserHomeDir(); err == nil {
		for _, relative := range []string{".docker", ".config/containers", ".local/share/containers"} {
			result = append(result, filepath.Join(home, filepath.FromSlash(relative)))
		}
	}
	for _, key := range []string{"DOCKER_HOST", "CONTAINER_HOST"} {
		if endpoint, err := url.Parse(os.Getenv(key)); err == nil && endpoint.Scheme == "unix" && endpoint.Path != "" {
			result = append(result, endpoint.Path)
		}
	}
	return result
}

func replace(cmd *exec.Cmd, binary string, args []string) error {
	path, err := exec.LookPath(binary)
	if err != nil {
		return fmt.Errorf("isolation backend unavailable: %w", err)
	}
	cmd.Path, cmd.Args = path, append([]string{path}, args...)
	return nil
}

func InternalAvailable() bool {
	binary := "bwrap"
	if runtime.GOOS == "darwin" {
		binary = "sandbox-exec"
	}
	if runtime.GOOS == "windows" {
		return windowsAvailable()
	}
	_, err := exec.LookPath(binary)
	return err == nil
}

// sandboxHome exposes the account's home directory, and therefore its user
// configuration, only when the Files policy already grants that directory.
func sandboxHome(policy usage.Policy) string {
	if policy.Files != "user" && policy.Files != "system" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

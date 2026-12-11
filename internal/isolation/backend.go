package isolation

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type Backend struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

func Available(ctx context.Context) []Backend {
	result := []Backend{{Name: "internal", Available: internalAvailable()}}
	for _, name := range []string{"docker", "podman"} {
		probe, cancel := context.WithTimeout(ctx, 3*time.Second)
		_, err := exec.CommandContext(probe, name, "info").Output()
		cancel()
		item := Backend{Name: name, Available: err == nil}
		if err != nil {
			item.Reason = "Runtime is not installed or its service is unavailable"
		}
		result = append(result, item)
	}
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
	if policy.Level == "full" || host {
		if runtime.GOOS == "windows" && webaccess.Managed(ctx) && !webaccess.Open(ctx) {
			return nil, fmt.Errorf("Windows host execution cannot enforce the selected Web policy; use the Internal sandbox")
		}
		return webbridge.Isolate(ctx, cmd)
	}
	if policy.Level == "read-only" {
		return nil, fmt.Errorf("Usage read only blocks command execution")
	}
	socket, close, err := webbridge.Gateway(ctx)
	if err != nil {
		return nil, err
	}
	if socket != "" {
		cmd.Env = append(cmd.Environ(), "SOLOMON_WEB_SOCKET="+socket)
	}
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
	return result, nil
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

func internalAvailable() bool {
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

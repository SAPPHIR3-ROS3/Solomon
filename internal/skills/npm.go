package skills

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

func RequireNpm(ctx context.Context) (err error) {
	defer func() {
		if err != nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "npm requirement check failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
	}()
	path, err := exec.LookPath("npm")
	if err != nil || path == "" {
		return npmInstallError("npm not found", nil)
	}
	cmd := childproc.CommandContext(ctx, "npm", "--version")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return npmInstallError("npm is not working", err)
	}
	return nil
}

func npmInstallError(prefix string, runErr error) error {
	step := nodeInstallCommand()
	var msg string
	if strings.HasPrefix(step, "https://") {
		msg = fmt.Sprintf("%s: install Node.js from %s (needed for the skills CLI and ~/.agents/skills)", prefix, step)
	} else {
		msg = fmt.Sprintf("%s: on this system install Node.js with:\n\n\t%s\n\n(then the skills CLI can use npm/npx under ~/.agents/skills)", prefix, step)
	}
	if runErr != nil {
		return fmt.Errorf("%s\n\ncause: %w", msg, runErr)
	}
	return fmt.Errorf("%s", msg)
}

func nodeInstallCommand() string {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("winget"); err == nil {
			return `winget install --id OpenJS.NodeJS.LTS -e --accept-source-agreements --accept-package-agreements`
		}
		if _, err := exec.LookPath("choco"); err == nil {
			return `choco install nodejs-lts -y`
		}
		return "https://nodejs.org/en/download/"
	case "darwin":
		if _, err := exec.LookPath("brew"); err == nil {
			return "brew install node"
		}
		return "https://nodejs.org/en/download/"
	case "linux":
		return linuxNodeInstallCommand()
	default:
		return "https://nodejs.org/en/download/"
	}
}

func linuxNodeInstallCommand() string {
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		id, idLike := parseOsRelease(b)
		id = strings.ToLower(strings.TrimSpace(id))
		idLike = strings.ToLower(strings.TrimSpace(idLike))
		switch {
		case id == "alpine":
			return "apk add nodejs npm"
		case id == "arch" || id == "manjaro" || id == "endeavouros":
			return "sudo pacman -S --needed nodejs npm"
		case id == "fedora" || id == "rhel" || id == "centos" || id == "rocky" || id == "almalinux":
			return "sudo dnf install -y nodejs npm"
		case strings.Contains(idLike, "rhel") || strings.Contains(idLike, "fedora"):
			return "sudo dnf install -y nodejs npm"
		case id == "opensuse-tumbleweed" || id == "opensuse-leap" || strings.HasPrefix(id, "opensuse"):
			return "sudo zypper install -y nodejs npm"
		case id == "ubuntu" || id == "debian" || id == "linuxmint" || id == "pop" || strings.Contains(idLike, "debian") || strings.Contains(idLike, "ubuntu"):
			return "sudo apt-get update && sudo apt-get install -y nodejs npm"
		}
	}
	if _, err := exec.LookPath("apt-get"); err == nil {
		return "sudo apt-get update && sudo apt-get install -y nodejs npm"
	}
	if _, err := exec.LookPath("apt"); err == nil {
		return "sudo apt update && sudo apt install -y nodejs npm"
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		return "sudo dnf install -y nodejs npm"
	}
	if _, err := exec.LookPath("yum"); err == nil {
		return "sudo yum install -y nodejs npm"
	}
	if _, err := exec.LookPath("pacman"); err == nil {
		return "sudo pacman -S --needed nodejs npm"
	}
	if _, err := exec.LookPath("zypper"); err == nil {
		return "sudo zypper install -y nodejs npm"
	}
	if _, err := exec.LookPath("apk"); err == nil {
		return "apk add nodejs npm"
	}
	return "https://nodejs.org/en/download/package-manager/"
}

func parseOsRelease(data []byte) (id, idLike string) {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"`)
		switch key {
		case "ID":
			id = val
		case "ID_LIKE":
			idLike = val
		}
	}
	return id, idLike
}

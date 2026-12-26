package virtualization

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var machineName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.-]{0,79}$`)

func locate(binary string, dirs ...string) string {
	if _, err := exec.LookPath(binary); err == nil {
		return binary
	}
	name := binary
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return filepath.Join(dir, name)
		}
	}
	return binary
}

func newMachine(r Request) error {
	if !machineName.MatchString(r.Name) {
		return fmt.Errorf("invalid name %q; use letters, digits, spaces, dots, dashes and underscores", r.Name)
	}
	return vmOptions(r)
}

func machineList(r Request, command string, run func(context.Context) (Result, error)) (Plan, error) {
	if r.Resource != "" {
		return Plan{}, fmt.Errorf("resource applies only to containers")
	}
	return Plan{Command: command, Run: run}, nil
}

func forwardedPorts(values []string) ([]Port, error) {
	ports := make([]Port, len(values))
	for i, value := range values {
		port, err := ParsePort(value)
		if err != nil {
			return nil, err
		}
		if net.ParseIP(port.Address).To4() == nil {
			return nil, fmt.Errorf("ports of virtual machines are forwarded only from IPv4 addresses")
		}
		ports[i] = port
	}
	return ports, nil
}

func undo(ctx context.Context, cause error, clean func(context.Context) error) error {
	limited, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := clean(limited); err != nil {
		return errors.Join(cause, fmt.Errorf("the incomplete virtual machine was not removed: %w", err))
	}
	return cause
}

func tailLines(output string, count int) string {
	output = strings.TrimRight(output, "\r\n")
	if output == "" {
		return ""
	}
	lines := strings.SplitAfter(output+"\n", "\n")
	return strings.Join(lines[max(0, len(lines)-count-1):], "")
}

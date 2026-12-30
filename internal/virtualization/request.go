package virtualization

import (
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type Mount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

func (m Mount) Bind() bool {
	return strings.ContainsAny(m.Source, `/\`) || strings.HasPrefix(m.Source, ".") || strings.HasPrefix(m.Source, "~")
}

type Request struct {
	Action         string            `json:"action"`
	Engine         string            `json:"engine"`
	Resource       string            `json:"resource"`
	Name           string            `json:"name"`
	Image          string            `json:"image"`
	Command        []string          `json:"command"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env"`
	Mounts         []Mount           `json:"mounts"`
	Ports          []string          `json:"ports"`
	Network        string            `json:"network"`
	MemoryMB       int               `json:"memoryMB"`
	CPUs           int               `json:"cpus"`
	DiskGB         int               `json:"diskGB"`
	ISO            string            `json:"iso"`
	Snapshot       string            `json:"snapshot"`
	Tail           int               `json:"tail"`
	Force          bool              `json:"force"`
	Volumes        bool              `json:"volumes"`
	TimeoutSeconds int               `json:"timeoutSeconds"`
}

var actions = []string{
	"status", "list", "stats", "inspect", "logs", "register", "create", "start", "stop", "restart", "pause", "resume",
	"kill", "remove", "exec", "pull", "snapshots", "snapshot", "restore", "deleteSnapshot", "cli",
}

func (r Request) FreeRead() bool {
	return r.Action == "status" || r.Action == "list" || r.Action == "stats"
}

func (r Request) named() bool {
	return !slices.Contains([]string{"status", "list", "stats", "pull", "cli"}, r.Action)
}

func (r Request) Validate() error {
	if !slices.Contains(actions, r.Action) {
		return fmt.Errorf("unknown action %q; use one of %s", r.Action, strings.Join(actions, ", "))
	}
	if r.named() && r.Name == "" {
		return fmt.Errorf("name is required")
	}
	for field, value := range map[string]string{"name": r.Name, "image": r.Image, "network": r.Network, "iso": r.ISO, "snapshot": r.Snapshot} {
		if strings.HasPrefix(value, "-") || strings.ContainsFunc(value, unicode.IsControl) {
			return fmt.Errorf("invalid %s %q", field, value)
		}
	}
	for field, value := range map[string]int{"memoryMB": r.MemoryMB, "cpus": r.CPUs, "diskGB": r.DiskGB, "tail": r.Tail} {
		if value < 0 {
			return fmt.Errorf("%s must not be negative", field)
		}
	}
	if r.TimeoutSeconds < 0 || r.TimeoutSeconds > 3600 {
		return fmt.Errorf("timeoutSeconds must be between 1 and 3600")
	}
	switch r.Action {
	case "exec", "register":
		if len(r.Command) == 0 {
			return fmt.Errorf("command is required")
		}
	case "pull":
		if r.Image == "" {
			return fmt.Errorf("image is required")
		}
	case "snapshot", "restore", "deleteSnapshot":
		if r.Snapshot == "" {
			return fmt.Errorf("snapshot is required")
		}
	case "cli":
		if len(r.Args) == 0 {
			return fmt.Errorf("args are required")
		}
	}
	return nil
}

func (r Request) environment() ([]string, error) {
	result := make([]string, 0, len(r.Env))
	for _, key := range slices.Sorted(maps.Keys(r.Env)) {
		if key == "" || strings.ContainsAny(key, "=\x00") {
			return nil, fmt.Errorf("invalid environment variable name %q", key)
		}
		result = append(result, key+"="+r.Env[key])
	}
	return result, nil
}

type Port struct {
	Address  string
	Host     int
	Guest    int
	Protocol string
}

func ParsePort(value string) (Port, error) {
	invalid := fmt.Errorf("invalid port %q; use host:guest, optionally with an address before it and /udp after it", value)
	mapping, protocol, ok := strings.Cut(value, "/")
	if !ok {
		protocol = "tcp"
	}
	if protocol != "tcp" && protocol != "udp" {
		return Port{}, invalid
	}
	split := strings.LastIndex(mapping, ":")
	if split < 0 {
		return Port{}, invalid
	}
	address, host := "127.0.0.1", mapping[:split]
	if at := strings.LastIndex(host, ":"); at >= 0 {
		address, host = strings.Trim(host[:at], "[]"), host[at+1:]
		if net.ParseIP(address) == nil {
			return Port{}, invalid
		}
	}
	hostPort, hostErr := strconv.ParseUint(host, 10, 16)
	guestPort, guestErr := strconv.ParseUint(mapping[split+1:], 10, 16)
	if hostErr != nil || guestErr != nil || hostPort == 0 || guestPort == 0 {
		return Port{}, invalid
	}
	return Port{Address: address, Host: int(hostPort), Guest: int(guestPort), Protocol: protocol}, nil
}

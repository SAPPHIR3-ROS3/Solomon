package server

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func viteAllowedHosts() string {
	var hosts []string
	if name, err := os.Hostname(); err == nil {
		hosts = appendHostname(hosts, name)
	}
	if !hasTailscaleAddress() {
		return strings.Join(hosts, ",")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := childproc.CommandContext(ctx, "tailscale", "status", "--json")
	configureManagedProcess(cmd)
	if data, err := cmd.Output(); err == nil {
		hosts = appendHostname(hosts, tailscaleDNSName(data))
	}
	return strings.Join(hosts, ",")
}

func hasTailscaleAddress() bool {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && isTailscaleIPv4(network.IP) {
			return true
		}
	}
	return false
}

func tailscaleDNSName(data []byte) string {
	var status struct {
		BackendState   string
		CurrentTailnet *struct{ MagicDNSEnabled bool }
		Self           *struct{ DNSName string }
	}
	if json.Unmarshal(data, &status) != nil || status.BackendState != "Running" || status.Self == nil || status.CurrentTailnet == nil || !status.CurrentTailnet.MagicDNSEnabled {
		return ""
	}
	return status.Self.DNSName
}

func appendHostname(hosts []string, name string) []string {
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	if name == "" || strings.ContainsAny(name, " ,/\\:@?#\r\n\t") {
		return hosts
	}
	return append(hosts, name)
}

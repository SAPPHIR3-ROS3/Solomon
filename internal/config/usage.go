package config

import (
	"fmt"
	"slices"
)

var usageOrder = []string{"read-only", "ask", "ask-execution", "full"}

func ValidUsage(value string) bool { return slices.Contains(usageOrder, value) }
func ValidIsolationBackend(value string) bool {
	return slices.Contains([]string{"internal", "docker", "podman"}, value)
}

func (policy AgentPermissionPolicy) ResolveUsage(requested string) (string, error) {
	if requested == "" {
		requested = policy.Usage
	}
	level := slices.Index(usageOrder, requested)
	if level < 0 {
		return "", fmt.Errorf("unknown Usage level %q", requested)
	}
	if level > slices.Index(usageOrder, policy.MaxUsage) {
		return "", fmt.Errorf("Usage level %q exceeds the authorized maximum %q", requested, policy.MaxUsage)
	}
	return requested, nil
}

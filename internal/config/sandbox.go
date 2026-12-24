package config

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	to "github.com/pelletier/go-toml/v2"
)

const sandboxEnvironmentKey = "sandbox.environment"

type Sandbox struct {
	Environment []string `toml:"environment,omitempty"`
}

var (
	environmentName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reservedEnvironment = []string{"PATH", "HOME", "USERPROFILE", "PWD", "TMPDIR", "TMPPREFIX", "TEMP", "TMP"}
	reservedPrefixes    = []string{"SOLOMON_", "GIT_CONFIG_"}
)

func ParseSandboxEnvironment(value string) ([]string, error) {
	names := []string{}
	for _, name := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		if !environmentName.MatchString(name) {
			return nil, fmt.Errorf("%q is not a variable name; enter names only, without values", strings.SplitN(name, "=", 2)[0])
		}
		if reservedSandboxVariable(name) {
			return nil, fmt.Errorf("%s is managed by the sandbox", name)
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func reservedSandboxVariable(name string) bool {
	name = strings.ToUpper(name)
	return slices.Contains(reservedEnvironment, name) || slices.ContainsFunc(reservedPrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}

func SandboxEnvironment() []string {
	path, err := paths.ConfigPath()
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var root struct {
		Sandbox Sandbox `toml:"sandbox"`
	}
	if to.Unmarshal(data, &root) != nil {
		return nil
	}
	return slices.DeleteFunc(root.Sandbox.Environment, func(name string) bool {
		return !environmentName.MatchString(name) || reservedSandboxVariable(name)
	})
}

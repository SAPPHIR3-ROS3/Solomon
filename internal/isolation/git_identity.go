package isolation

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
)

func gitIdentityEnvironment(dir string, current func(string) string, withIdentity bool) map[string]string {
	env := map[string]string{}
	if withIdentity {
		if name := hostGitConfig(dir, "user.name"); name != "" {
			env["GIT_AUTHOR_NAME"], env["GIT_COMMITTER_NAME"] = name, name
		}
		if email := hostGitConfig(dir, "user.email"); email != "" {
			env["GIT_AUTHOR_EMAIL"], env["GIT_COMMITTER_EMAIL"] = email, email
		}
	}
	count, _ := strconv.Atoi(strings.TrimSpace(current("GIT_CONFIG_COUNT")))
	if count < 0 {
		count = 0
	}
	env["GIT_CONFIG_KEY_"+strconv.Itoa(count)] = "user.useConfigOnly"
	env["GIT_CONFIG_VALUE_"+strconv.Itoa(count)] = "true"
	env["GIT_CONFIG_COUNT"] = strconv.Itoa(count + 1)
	return env
}

func hostGitConfig(dir, key string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	args := []string{"config", "--get", key}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	output, err := childproc.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}

func applyGitIdentityToPolicy(environment map[string]string, dir string) map[string]string {
	merged := make(map[string]string, len(environment)+8)
	for key, value := range environment {
		merged[key] = value
	}
	for key, value := range gitIdentityEnvironment(dir, func(key string) string { return merged[key] }, true) {
		merged[key] = value
	}
	return merged
}

func applyGitIdentityToCommand(cmd *exec.Cmd) {
	env := cmd.Environ()
	lookup := func(key string) string {
		value := ""
		for _, entry := range env {
			if name, rest, ok := strings.Cut(entry, "="); ok && strings.EqualFold(name, key) {
				value = rest
			}
		}
		return value
	}
	for key, value := range gitIdentityEnvironment(cmd.Dir, lookup, false) {
		env = append(env, key+"="+value)
	}
	cmd.Env = env
}

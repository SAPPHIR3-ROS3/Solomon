package isolation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

const gitIdentityKeys = `^(user|author|committer)\.(name|email)$`

var (
	gitVersion         = regexp.MustCompile(`\d+\.\d+`)
	gitIdentityCache   sync.Map
	hostGitVersion     atomic.Value
	installedGitSystem atomic.Value
)

func writeGitIdentity(policy usage.Policy, dir string) (string, func()) {
	keep := func() {}
	container := policy.Backend == "docker" || policy.Backend == "podman"
	if container && runtime.GOOS != "linux" || !gitSupportsSystemFile() {
		return "", keep
	}
	identity := hostGitIdentity(dir)
	repositories := administratorRepositories(dir)
	if len(identity) == 0 && len(repositories) == 0 {
		return "", keep
	}
	folder, err := os.MkdirTemp("", "solomon-git-*")
	if err != nil {
		return "", keep
	}
	cleanup := func() { _ = os.RemoveAll(folder) }
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		cleanup()
		return "", keep
	}
	path := filepath.Join(real, "gitconfig")
	if err := os.WriteFile(path, []byte(gitIdentityFile(identity, repositories, gitSystemInclude(policy))), 0600); err != nil {
		cleanup()
		return "", keep
	}
	return path, cleanup
}

func gitIdentityFile(identity map[string]string, repositories []string, system string) string {
	var content strings.Builder
	for _, section := range []string{"user", "author", "committer"} {
		for _, name := range []string{"name", "email"} {
			if value := identity[section+"."+name]; value != "" {
				fmt.Fprintf(&content, "[%s]\n\t%s = %s\n", section, name, gitConfigValue(value))
			}
		}
	}
	if system != "" {
		fmt.Fprintf(&content, "[include]\n\tpath = %s\n", gitConfigValue(filepath.ToSlash(system)))
	}
	for _, path := range repositories {
		path = filepath.ToSlash(path)
		fmt.Fprintf(&content, "[safe]\n\tdirectory = %s\n\tdirectory = %s\n", gitConfigValue(path), gitConfigValue(path+"/*"))
	}
	return content.String()
}

func gitConfigValue(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`).Replace(value) + `"`
}

func hostGitIdentity(dir string) map[string]string {
	identity := readGitIdentity(dir, "--global", "--includes")
	if identity["user.name"] == "" || identity["user.email"] == "" {
		for key, value := range readGitIdentity(dir) {
			if identity[key] == "" {
				identity[key] = value
			}
		}
	}
	for _, field := range []string{"name", "email"} {
		for _, role := range []string{"AUTHOR", "COMMITTER"} {
			if identity["user."+field] == "" {
				identity["user."+field] = os.Getenv("GIT_" + role + "_" + strings.ToUpper(field))
			}
		}
	}
	for key, value := range identity {
		if value == "" {
			delete(identity, key)
		}
	}
	return identity
}

func readGitIdentity(dir string, scope ...string) map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args := append([]string{"config"}, scope...)
	args = append(args, "-z", "--get-regexp", gitIdentityKeys)
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	key := strings.Join(append([]string{os.Getenv("HOME"), os.Getenv("GIT_CONFIG_GLOBAL")}, args...), "\x00")
	output, err := childproc.CommandContext(ctx, "git", args...).Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		if cached, ok := gitIdentityCache.Load(key); ok {
			output, err = cached.([]byte), nil
		}
	} else if err == nil {
		gitIdentityCache.Store(key, output)
	}
	identity := map[string]string{}
	if err != nil {
		return identity
	}
	for _, entry := range strings.Split(string(output), "\x00") {
		if name, value, ok := strings.Cut(entry, "\n"); ok {
			identity[name] = strings.TrimSpace(value)
		}
	}
	return identity
}

func gitSystemInclude(policy usage.Policy) string {
	if disabled, _ := strconv.ParseBool(os.Getenv("GIT_CONFIG_NOSYSTEM")); disabled {
		return ""
	}
	system := gitSystemFile()
	if system == "" || runtime.GOOS == "linux" {
		return system
	}
	roots, err := allowedRoots(policy)
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(filepath.FromSlash(system))
	visible, masked := sandboxView(roots, policy.Backend)
	if err != nil || !within(real, visible) || within(real, masked) {
		return ""
	}
	return real
}

func gitSystemFile() string {
	if path := os.Getenv("GIT_CONFIG_SYSTEM"); path != "" {
		return path
	}
	if runtime.GOOS == "linux" {
		return "/etc/gitconfig"
	}
	return installedGitSystemFile()
}

func installedGitSystemFile() string {
	return hostGitFact(&installedGitSystem, func(output string) string {
		origin, _, _ := strings.Cut(output, "\x00")
		path, found := strings.CutPrefix(origin, "file:")
		if !found || !filepath.IsAbs(filepath.FromSlash(path)) {
			return ""
		}
		return path
	}, "config", "--system", "--show-origin", "-z", "--list")
}

func gitSupportsSystemFile() bool {
	version := hostGitFact(&hostGitVersion, func(output string) string { return gitVersion.FindString(output) }, "version")
	major, minor, _ := strings.Cut(version, ".")
	majorNumber, _ := strconv.Atoi(major)
	minorNumber, _ := strconv.Atoi(minor)
	return majorNumber > 2 || majorNumber == 2 && minorNumber >= 32
}

func hostGitFact(known *atomic.Value, parse func(string) string, args ...string) string {
	if value, ok := known.Load().(string); ok {
		return value
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := childproc.CommandContext(ctx, "git", args...).Output()
	if err != nil {
		return ""
	}
	value := parse(string(output))
	if value != "" {
		known.Store(value)
	}
	return value
}

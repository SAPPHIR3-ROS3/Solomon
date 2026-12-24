package isolation

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

var plainVariables = []string{
	"LANG", "LANGUAGE", "LC_ALL", "LC_ADDRESS", "LC_COLLATE", "LC_CTYPE", "LC_IDENTIFICATION", "LC_MEASUREMENT", "LC_MESSAGES",
	"LC_MONETARY", "LC_NAME", "LC_NUMERIC", "LC_PAPER", "LC_TELEPHONE", "LC_TIME",
	"TZ", "EDITOR", "VISUAL", "USER", "LOGNAME", "NO_COLOR",
}

var directoryVariables = []string{
	"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_CONFIG_DIRS", "XDG_DATA_DIRS",
	"ANDROID_HOME", "ANDROID_SDK_ROOT", "ANDROID_NDK_HOME", "ANDROID_NDK_ROOT", "JAVA_HOME", "GRADLE_HOME", "GRADLE_USER_HOME", "MAVEN_HOME", "M2_HOME", "SDKMAN_DIR",
	"GOROOT", "GOPATH", "CARGO_HOME", "RUSTUP_HOME", "DOTNET_ROOT", "FLUTTER_ROOT", "SWIFTLY_HOME_DIR", "SWIFTLY_BIN_DIR",
	"NVM_DIR", "VOLTA_HOME", "PNPM_HOME", "BUN_INSTALL", "PYENV_ROOT", "RBENV_ROOT", "HOMEBREW_PREFIX",
}

func hostEnvironment(policy usage.Policy) (map[string]string, error) {
	roots, err := allowedRoots(policy)
	if err != nil {
		return nil, err
	}
	environment := map[string]string{}
	add := func(name, value string) {
		if value != "" {
			environment[name] = value
		}
	}
	for _, name := range plainVariables {
		add(name, os.Getenv(name))
	}
	visible, masked := sandboxView(roots, policy.Backend)
	for _, name := range directoryVariables {
		dirs := slices.DeleteFunc(filepath.SplitList(os.Getenv(name)), func(dir string) bool {
			return !filepath.IsAbs(dir) || !reachable(filepath.Clean(dir), visible, masked)
		})
		add(name, strings.Join(dirs, string(os.PathListSeparator)))
	}
	for _, name := range config.SandboxEnvironment() {
		add(name, os.Getenv(name))
	}
	for name, value := range policy.Environment {
		if runtime.GOOS == "windows" {
			for existing := range environment {
				if strings.EqualFold(existing, name) {
					delete(environment, existing)
				}
			}
		}
		environment[name] = value
	}
	return environment, nil
}

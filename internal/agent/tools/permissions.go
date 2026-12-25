package tools

import (
	"context"
	"fmt"
	"runtime"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const permissionsPrefix = " Effective chat permissions: "

func PermissionDescription(ctx context.Context) string {
	policy, managed := usage.FromContext(ctx)
	if !managed {
		return ""
	}
	files := policy.Files
	if files == "" {
		files = "workspace"
	}
	backend := policy.Backend
	if backend == "" {
		backend = "internal"
	}
	var shell string
	switch policy.Level {
	case "read-only":
		shell = "Shell execution is blocked."
	case "ask":
		shell = fmt.Sprintf("Shell runs in the %s sandbox and requires approval for each command. Host execution is blocked.", backend)
	case "full":
		shell = "Shell uses the host execution path by default, subject to Web isolation."
	default:
		shell = fmt.Sprintf("Shell runs in the %s sandbox by default. trueshell=true requests host execution with approval, subject to Web isolation.", backend)
	}
	web := webaccess.Level(ctx)
	if web != "" && policy.Level != "read-only" {
		if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
			shell += " Web-managed shell commands may have an isolated loopback even on the host execution path. A process started inside an ordinary shell command ends with it and is not reachable from the user's browser; use sdk.StartShell with its ports for a server."
		} else {
			shell += " Web policy also applies to host commands."
		}
	}
	switch web {
	case "":
		web = "unmanaged"
	case "none":
		web = "none (web access blocked)"
	case "ask":
		web = "ask (web requests need approval)"
	case "ask-new-links":
		web = "ask-new-links (new links need approval)"
	case "open":
		web = "open (no Web approval required)"
	}
	return fmt.Sprintf(permissionsPrefix+"Files=%s, Web=%s, Usage=%s, configured sandbox=%s. %s Give every SDK call its own non-empty intent, shown in approval requests.", files, web, policy.Level, backend, shell)
}

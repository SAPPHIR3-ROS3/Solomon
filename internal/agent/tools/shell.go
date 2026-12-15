package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt/shellutils"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"

	"github.com/openai/openai-go/v2"
)

const shellAuthDiagnostics = "For gh auth status, keep the complete output and exit status. Check the underlying API error before concluding that credentials are invalid or expired, since DNS, proxy and Web policy failures can produce the same summary."

const shellDescription = "Run a shell command in the harness working directory. Use sdk.HTTPRequest for HTTP(S) APIs, including localhost. It applies the Web policy and reports HTTP status and body independently of the shell's network support. " + shellAuthDiagnostics

func signatureShell(command string, trueshell ...bool) {}

func shellOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("shell", shellDescription, map[string]any{
		"command":   map[string]any{"type": "string", "description": "Shell command to run"},
		"trueshell": map[string]any{"type": "boolean", "description": "Request user approval to run this command on the host instead of inside the sandbox. Defaults to false."},
		"intent":    map[string]any{"type": "string", "description": "Brief phrase describing why this command is being run"},
		"timeoutSeconds": map[string]any{
			"type":        "integer",
			"description": "Optional timeout in seconds for this command",
		},
		"filePaths": map[string]any{
			"type":        "array",
			"items":       map[string]any{"type": "string"},
			"description": "Existing files or directories needed outside the workspace by this Windows AppContainer command. They must be allowed by the Files policy. For new files, declare the containing directory.",
		},
	}, []string{"command", "intent"})
}

func appendShellDump(b *dumpBuilder) error {
	sig, err := tooling.FuncSignature(signatureShell)
	if err != nil {
		return err
	}
	b.addBlock("shell", shellDescription+" Requires intent (brief purpose). On Windows AppContainer, use filePaths for existing paths needed outside the workspace.", sig)
	return nil
}

func execShell(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, err
	}
	cmdRaw, ok := rawMap["command"]
	if !ok {
		return nil, fmt.Errorf("command required")
	}
	var command string
	if err := json.Unmarshal(cmdRaw, &command); err != nil {
		return nil, err
	}
	intentRaw, ok := rawMap["intent"]
	if !ok {
		return nil, fmt.Errorf("intent required")
	}
	var intent string
	if err := json.Unmarshal(intentRaw, &intent); err != nil {
		return nil, err
	}
	if strings.TrimSpace(intent) == "" {
		return nil, fmt.Errorf("intent must be a non-empty brief phrase")
	}
	var requested []string
	if value, ok := rawMap["filePaths"]; ok {
		if err := json.Unmarshal(value, &requested); err != nil {
			return nil, err
		}
		for i, path := range requested {
			path = strings.TrimSpace(path)
			if path == "" {
				return nil, fmt.Errorf("filePaths must contain non-empty paths")
			}
			absolute, err := absoluteProjectPath(env.ProjRoot, path)
			if err != nil {
				return nil, err
			}
			if err := currentProtectedConfig().check(absolute, false); err != nil {
				return nil, err
			}
			requested[i] = path
		}
	}
	paths := ShellFileChangePaths(env.ProjRoot, command)
	if err := checkProtectedCommand(env.ProjRoot, command, paths); err != nil {
		return nil, err
	}
	return WithFileChangeTrackingPaths(ctx, env, paths, func() (any, error) {
		return runShell(ctx, env, rawMap, command, intent, requested)
	})
}

func runShell(ctx context.Context, env *Env, rawMap map[string]json.RawMessage, command, intent string, requested []string) (any, error) {
	if env.ActivateInstructionsFromShellCommand != nil {
		env.ActivateInstructionsFromShellCommand(command)
	}
	sec := parseOptionalTimeoutSecs(rawMap)
	timeout := time.Minute
	if sec != nil {
		timeout = time.Duration(*sec) * time.Second
	}
	wd := env.ProjRoot
	if p, err := filepath.Abs(env.ProjRoot); err == nil {
		wd = p
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c := newShellCommand(cctx, wd, command, shellutils.ModelShell())
	var trueShell bool
	if value, ok := rawMap["trueshell"]; ok {
		if err := json.Unmarshal(value, &trueShell); err != nil {
			return nil, err
		}
	}
	if directApproved, err := webbridge.CheckDirectProtocols(cctx, command); err != nil {
		return nil, err
	} else if directApproved {
		cctx = webbridge.WithDirectApproved(cctx)
	}
	preparedAt := time.Now()
	closeWeb, err := isolation.PrepareShell(cctx, c, trueShell, requested)
	if elapsed := time.Since(preparedAt); elapsed >= time.Second || err != nil {
		params := map[string]any{"duration_ms": elapsed.Milliseconds()}
		if err != nil {
			params["error"] = err.Error()
		}
		logging.Diagnostic("shell sandbox preparation finished", params)
	}
	if err != nil {
		return nil, err
	}
	defer func() {
		started := time.Now()
		closeWeb()
		if elapsed := time.Since(started); elapsed >= time.Second {
			logging.Diagnostic("shell sandbox cleanup finished", map[string]any{"duration_ms": elapsed.Milliseconds()})
		}
	}()
	started := time.Now()
	out, err := isolation.CombinedOutput(c)
	logging.ProcessFinished(cctx, c, "tool.shell", started, err)
	if err != nil && c.Process == nil && webaccess.Managed(cctx) {
		return nil, fmt.Errorf("start Web-isolated shell: %w", err)
	}
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exit = ee.ExitCode()
		}
	}
	output := string(out)
	if policy, managed := usage.FromContext(cctx); managed && !trueShell &&
		(policy.Level != "full" || runtime.GOOS == "windows" && len(requested) > 0) {
		if hint := gitHubCLIAuthHint(output, policy); hint != "" {
			output = strings.TrimRight(output, "\n") + "\n\nSolomon: " + hint + "\n"
		}
	}
	m := map[string]any{"exit": exit, "output": output, "intent": intent}
	if err != nil && errors.Is(cctx.Err(), context.DeadlineExceeded) {
		m["shell_error"] = fmt.Sprintf("Command timed out after %s.", timeout)
	} else if err != nil && !errors.As(err, new(*exec.ExitError)) {
		logging.Log(logging.WARNING_LOG_LEVEL, "shell command failed", logging.LogOptions{Params: map[string]any{"error_type": fmt.Sprintf("%T", err), "intent": intent}})
		m["shell_error"] = err.Error()
	}
	return m, nil
}

func gitHubCLIAuthHint(output string, policy usage.Policy) string {
	output = strings.ToLower(output)
	hint := "A GitHub CLI authentication error does not establish that the token expired. Check the full API error for DNS, proxy or Web permission failures."
	switch {
	case runtime.GOOS == "windows" && (strings.Contains(output, "'gh' is not recognized") ||
		strings.Contains(output, "the term 'gh' is not recognized")):
		hint = "The Windows sandbox uses a restricted PATH. If gh is installed on the host, use an approved host command so it can resolve gh and use the host credential store."
	case strings.Contains(output, "you are not logged into any github hosts"),
		strings.Contains(output, "to get started with github cli, please run:  gh auth login"):
		if policy.Files != "user" && policy.Files != "system" {
			hint += " Files: User (or System) makes the home configuration available."
		}
	case strings.Contains(output, "gh:") && strings.Contains(output, "(http 401)"),
		strings.Contains(output, "the token in ") && strings.Contains(output, " is invalid."):
	default:
		return ""
	}
	hint += " If gh uses the system keyring, Files: User and attached config files do not give the sandbox access to the keyring."
	if policy.Level == "ask" {
		return hint + " Usage: Ask first allows sandbox execution only. To use the host keyring, select Usage: Ask for execution if permitted, then request trueshell=true."
	}
	hint += " To use the host credential store, request trueshell=true and obtain any required Usage and Web approvals."
	if runtime.GOOS == "windows" {
		hint += " Managed Web access on Windows requires the SolomonWFP service for host execution."
	}
	return hint
}

func NewShellCommand(ctx context.Context, dir, script string) *exec.Cmd {
	return newShellCommand(ctx, dir, script, shellutils.Effective())
}

func newShellCommand(ctx context.Context, dir, script, shell string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		if shell == "unknown" {
			systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
			if systemRoot == "" {
				systemRoot = strings.TrimSpace(os.Getenv("windir"))
			}
			if systemRoot != "" {
				shell = filepath.Join(systemRoot, "System32", "cmd.exe")
			} else {
				shell = "cmd.exe"
			}
		}
		base := strings.ToLower(filepath.Base(shell))
		var c *exec.Cmd
		switch base {
		case "cmd.exe":
			c = exec.CommandContext(ctx, shell, "/c", script)
		case "powershell.exe", "pwsh.exe":
			c = exec.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", script)
		default:
			c = exec.CommandContext(ctx, shell, "-c", script)
		}
		c.Dir = dir
		return c
	}
	if shell == "unknown" {
		c := exec.CommandContext(ctx, "sh", "-c", script)
		c.Dir = dir
		return c
	}
	c := exec.CommandContext(ctx, shell, "-c", script)
	c.Dir = dir
	return c
}

func parseOptionalTimeoutSecs(m map[string]json.RawMessage) *int {
	v, ok := m["timeoutSeconds"]
	if !ok {
		return nil
	}
	var n int
	if json.Unmarshal(v, &n) != nil {
		return nil
	}
	return &n
}

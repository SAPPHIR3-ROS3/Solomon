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

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt/shellutils"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/readable"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

const shellAuthDiagnostics = "For gh auth status, keep the complete output and exit status. Check the underlying API error before concluding that credentials are invalid or expired, since DNS, proxy and Web policy failures can produce the same summary."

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
	decoded, err := readable.Command(command)
	if err != nil {
		return nil, err
	}
	if decoded != command {
		if err := checkProtectedCommand(env.ProjRoot, decoded, ShellFileChangePaths(env.ProjRoot, decoded)); err != nil {
			return nil, err
		}
	}
	scope := shellscope.Analyze(env.ProjRoot, command)
	if err := checkFileLocks(env, scope.Paths); err != nil {
		return nil, err
	}
	background, ports, err := backgroundOptions(rawMap)
	if err != nil {
		return nil, err
	}
	if background {
		host := false
		if value, ok := rawMap["trueshell"]; ok {
			if err := json.Unmarshal(value, &host); err != nil {
				return nil, err
			}
		}
		result, err := startBackgroundShell(ctx, env, backgroundShell{command: command, intent: intent, ports: ports, host: host, filePaths: requested})
		if err == nil {
			noteFileUse(env, scope.Paths, result)
		}
		return result, err
	}
	result, err := withShellCheckpoint(env, command, scope, func(env *Env) (any, error) {
		return WithShellChangeTracking(ctx, env, command, func() (any, error) {
			return runShell(ctx, env, rawMap, command, intent, requested)
		})
	})
	if err == nil && scope.Unknown {
		noteLockedFiles(env, result)
	} else if err == nil {
		noteFileUse(env, scope.Paths, result)
	}
	return result, err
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
	cctx, cancel := approvalwait.WithTimeout(ctx, timeout)
	defer cancel()
	cctx, waits := webaccess.TrackWaits(cctx)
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
	cctx = withChatPorts(cctx, env)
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
	releaseTree, err := isolation.StopTree(c)
	if err != nil {
		return nil, err
	}
	defer releaseTree()
	started := time.Now()
	out, err := isolation.CombinedOutput(c)
	logging.ProcessFinished(cctx, c, "tool.shell", started, err)
	backgroundOutput := false
	if errors.Is(err, exec.ErrWaitDelay) && c.ProcessState != nil && c.ProcessState.Success() {
		// The command finished; only a process it left running holds the output.
		err, backgroundOutput = nil, true
	}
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
	webNote, webBlocked := waits.Report()
	if webNote != "" && (webBlocked || err != nil) {
		output = strings.TrimRight(output, "\n") + "\n\nSolomon: " + webNote + "\n"
	}
	webbridge.LogSchannelFailure(cctx, c, output)
	if policy, managed := usage.FromContext(cctx); managed && !trueShell &&
		(policy.Level != "full" || runtime.GOOS == "windows" && len(requested) > 0) {
		if hint := gitHubCLIAuthHint(output, policy); hint != "" {
			output = strings.TrimRight(output, "\n") + "\n\nSolomon: " + hint + "\n"
		}
	}
	m := map[string]any{"exit": exit, "output": output, "intent": intent}
	if webNote != "" {
		m["web_note"] = webNote
	}
	if backgroundOutput {
		m["shell_note"] = "The command finished, but a process it started in the background still holds its output; output written after the command ended is not captured."
	}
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

// shellWaitDelay bounds Wait once the shell has exited or been cancelled: a
// process it started in the background (a server) inherits the output pipes
// and would otherwise keep the tool call, and its file change lock, open
// until that process exits.
const shellWaitDelay = 5 * time.Second

func newShellCommand(ctx context.Context, dir, script, shell string) *exec.Cmd {
	c := newShellProcess(ctx, dir, script, shell)
	c.WaitDelay = shellWaitDelay
	return c
}

func newShellProcess(ctx context.Context, dir, script, shell string) *exec.Cmd {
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
			c = childproc.CommandContext(ctx, shell, "/c", script)
		case "powershell.exe", "pwsh.exe":
			c = childproc.CommandContext(ctx, shell, "-NoProfile", "-NonInteractive", "-Command", script)
		default:
			c = childproc.CommandContext(ctx, shell, "-c", script)
		}
		c.Dir = dir
		return c
	}
	if shell == "unknown" {
		c := childproc.CommandContext(ctx, "sh", "-c", script)
		c.Dir = dir
		return c
	}
	c := childproc.CommandContext(ctx, shell, "-c", script)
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

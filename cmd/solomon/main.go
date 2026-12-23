package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	helperinstall "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	servercli "github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomon/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands/connect"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/multiline"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/providersetup"
	sandboxworker "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/worker"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
)

func init() {
	config.RolesModelLister = connect.ListModelsForProviderAll
}

func expandPathArg(raw string) string {
	if raw == "~" {
		if h, err := os.UserHomeDir(); err == nil {
			return h
		}
		return raw
	}
	if strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, "~\\") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, raw[2:])
		}
	}
	return raw
}

func resolveREPLWorkingDir(args []string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if len(args) < 2 {
		return home, nil
	}
	raw := expandPathArg(args[1])
	abs, err := filepath.Abs(filepath.Clean(raw))
	if err != nil {
		return home, nil
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return home, nil
	}
	return abs, nil
}

func main() {
	useDaemonSecrets(os.Args)
	if len(os.Args) == 3 && os.Args[1] == "install-permission-helper" && os.Args[2] == "--local-test" {
		if err := helperinstall.LocalTestHelper(context.Background(), os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "install-permission-helper" {
		if err := helperinstall.PermissionHelper(context.Background(), os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) >= 2 && os.Args[1] == "support" {
		if err := runSupport(os.Args[2:], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "vault" {
		if err := runVault(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "storage" {
		var err error
		switch {
		case len(os.Args) == 3 && os.Args[2] == "verify-legacy-projects":
			err = verifyLegacyRegistry(context.Background(), os.Stdout)
		case len(os.Args) == 3 && os.Args[2] == "verify-legacy-chats":
			err = verifyLegacyChats(context.Background(), os.Stdout)
		default:
			err = fmt.Errorf("usage: solomon storage verify-legacy-projects|verify-legacy-chats")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "instructions" && os.Args[2] == "restore-global" {
		if err := paths.RestoreGlobalAgents(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "Restored global AGENTS.md.")
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "acp" {
		if err := runACP(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if lifecycle.RunUpdateCommand(os.Args) {
		return
	}
	if sourcebuild.RunCommand(os.Args) {
		return
	}
	if len(os.Args) < 3 || os.Args[1] != "server" || os.Args[2] != "run" {
		if len(os.Args) < 3 || os.Args[1] != "version" || os.Args[2] != "--binary" {
			commands.SetVersionProvider(serverruntime.RunningVersion)
		}
	}
	daemonTUIChild := len(os.Args) >= 2 && os.Args[1] == "--daemon-tui"
	if daemonTUIChild {
		_ = os.Setenv("SOLOMON_DAEMON_TUI", "1")
		// The daemon launches this hidden form inside the PTY. Strip the marker
		// before the regular startup path so the child runs the existing REPL
		// against the directory supplied by the daemon.
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	}
	if cliHelpRequested(os.Args) {
		writeCLIHelp(os.Stdout)
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "interface" {
		if err := commands.Interface(commands.Deps{Out: os.Stdout}, append([]string{"solomon interface"}, os.Args[2:]...)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "image" {
		if err := runImageCLI(context.Background(), os.Args[2:], os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "access" {
		if err := commands.RunAccess(context.Background(), os.Stdout, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Sandbox entry points must run without touching the desktop installation
	// or requesting access to the user's Solomon home.
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "web-request":
			if err := webbridge.RunRequest(context.Background(), os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "web-connect":
			if err := tunnel.RunConnect(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "web-ssh":
			os.Exit(tunnel.RunSSH(os.Args[2:]))
		case "web-proxy-child":
			os.Exit(webbridge.RunProxyChild(os.Args[2:]))
		case "web-browser-child":
			if err := webbridge.RunBrowserChild(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "sandbox-worker":
			sandboxworker.Main()
			return
		}
	}
	if !daemonTUIChild && desktopSetupRequired(os.Args) {
		if _, err := prepareDesktop(); err != nil {
			fmt.Fprintf(os.Stderr, "Unable to complete Solomon desktop setup: %v\nRetry this command when the release download is available.\n", err)
			os.Exit(1)
		}
	}
	if len(os.Args) >= 2 && os.Args[1] == "version" {
		commands.WriteVersion(os.Stdout)
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "desktop" {
		if err := launchDesktop(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "upgrade" {
		runUpgradeCLI()
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "init" {
		if err := config.EnsureDefaultFile(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "templates" && os.Args[2] == "install" {
		runTemplatesInstall()
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "server" {
		if len(os.Args) >= 3 && os.Args[2] == "start" {
			if err := repairDesktopForDaemonStart(); err != nil {
				fmt.Fprintln(os.Stderr, "Unable to migrate Solomon desktop:", err)
				os.Exit(1)
			}
		}
		if err := servercli.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Unix PTYs and Windows ConPTY both run the TUI in the daemon.
	if !daemonTUIChild && daemonTUIRequested(os.Args) {
		if err := runDaemonTUI(os.Args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	ctx := context.Background()
	lroot, err := paths.SolomonHome()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := paths.EnsureGlobalAgentsPath(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if kind, _ := detectExecSubcommand(os.Args); kind != execNone {
		ensureVaultDaemon(ctx)
	}
	// Loading the configuration already logs, when the vault does not answer.
	logging.LogInit(logging.INFO_LOG_LEVEL)
	if err := logging.Configure(logging.Config{
		DatabaseHome: lroot,
		Dir:          filepath.Join(lroot, "logs"), WriteConsole: false, WriteFile: true, Retention: 7,
	}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "configure logging failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
	cfg, configExisted, err := config.LoadStartup()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if cfg != nil && cfg.LogLevel != "" {
		if lvl, err := logging.ParseLevel(cfg.LogLevel); err == nil {
			_ = logging.SetGlobalLevel(lvl)
		}
	}
	termcolor.Init(termcolor.InitOptions{Out: os.Stdout})
	logging.Log(logging.INFO_LOG_LEVEL, "Solomon starting")
	if kind, rest := detectExecSubcommand(os.Args); kind != execNone {
		runExecCLI(ctx, kind, rest, cfg)
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "add" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "get working directory failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		root, hex, err := project.Resolve(wd)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "resolve project failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, `usage: solomon add npx ... | skills.sh | skill <.md> [name] [global|project|local]`)
			logging.Log(logging.WARNING_LOG_LEVEL, "CLI add: invalid usage")
			os.Exit(2)
		}
		deps := commands.Deps{
			Ctx:      ctx,
			Out:      os.Stdout,
			Stdin:    os.Stdin,
			ProjHex:  hex,
			ProjRoot: root,
		}
		logging.Log(logging.INFO_LOG_LEVEL, "CLI skill add")
		if err := commands.Add(deps, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "CLI skill add failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "remove" {
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "get working directory failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		root, hex, err := project.Resolve(wd)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "resolve project failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		if len(os.Args) < 4 {
			fmt.Fprintln(os.Stderr, `usage: solomon remove skill <name>`)
			logging.Log(logging.WARNING_LOG_LEVEL, "CLI remove: invalid usage")
			os.Exit(2)
		}
		deps := commands.Deps{
			Ctx:      ctx,
			Out:      os.Stdout,
			Stdin:    os.Stdin,
			ProjHex:  hex,
			ProjRoot: root,
		}
		logging.Log(logging.INFO_LOG_LEVEL, "CLI skill remove")
		if err := commands.Remove(deps, os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "CLI skill remove failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
		return
	}
	rl, readLine, rlErr := agentruntime.NewREPLReadline(termcolor.WrapUserReadline("You: "))
	if rlErr != nil {
		fmt.Fprintln(os.Stderr, rlErr)
		logging.Log(logging.ERROR_LOG_LEVEL, "readline init failed", logging.LogOptions{Params: map[string]any{"err": rlErr.Error()}})
		os.Exit(1)
	}
	if rl != nil {
		defer rl.Close()
	}
	setupIO := config.PromptIO{Stdin: os.Stdin, Out: os.Stdout, ReadLine: readLine}
	if err := providersetup.RunInitialSetup(setupIO, os.Stderr, cfg, configExisted); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "initial setup failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
	if err := prompt.StartupTemplates(cfg, os.Stdout, readLine); err != nil {
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "prompt template startup failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
	config.WriteConfigSetupWarning(os.Stderr, cfg)
	var prov *config.Provider
	if !config.NeedsOnboard(cfg) {
		prov, err = config.ResolveProvider(cfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			logging.Log(logging.ERROR_LOG_LEVEL, "resolve provider failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
			os.Exit(1)
		}
	}
	replArgs := os.Args
	if runtime.GOOS == "windows" && len(replArgs) >= 2 && (replArgs[1] == "tui" || replArgs[1] == "attach") {
		replArgs = append([]string{replArgs[0]}, replArgs[2:]...)
	}
	wd, err := resolveREPLWorkingDir(replArgs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "resolve repl working directory failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
	root, hex, err := project.Resolve(wd)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "resolve project failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
	sessParams := map[string]any{"model": cfg.Current.Model, "project_hex": hex, "workspace": root}
	if prov != nil {
		sessParams["provider"] = prov.Name
	}
	logging.Log(logging.INFO_LOG_LEVEL, "interactive session", logging.LogOptions{Params: sessParams})
	cursorint.KickSidecarIfConfigured(ctx, cfg, root, cursorint.DiscardBootstrap{})
	if rl == nil {
		var err2 error
		rl, _, err2 = agentruntime.NewREPLReadline(termcolor.WrapUserReadline("You: "))
		if err2 != nil {
			fmt.Fprintln(os.Stderr, err2)
			logging.Log(logging.ERROR_LOG_LEVEL, "readline init failed", logging.LogOptions{Params: map[string]any{"err": err2.Error()}})
			os.Exit(1)
		}
		if rl == nil {
			fmt.Fprintln(os.Stderr, "interactive session requires a terminal")
			os.Exit(1)
		}
		defer rl.Close()
	}

	sess := &chatstore.Session{
		ID:                     "",
		Title:                  "",
		CreatedAt:              time.Now(),
		LastMessageAt:          time.Now(),
		Messages:               nil,
		CheckpointLast:         -1,
		CheckpointCP0:          true,
		CheckpointBranchSuffix: "",
		ForkChildCount:         nil,
		Branches:               nil,
		LastCommitOID:          "",
	}
	if daemonTUIChild {
		restored, err := chatstore.ReadTerminalChat(os.Getenv("SOLOMON_TERMINAL_ID"), hex)
		if err == nil {
			sess = restored
		} else if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "restore terminal chat:", err)
		}
	}
	multiline.EnsureCookedTTY()
	rt := agentruntime.NewRuntime(rl, cfg, prov, hex, root, sess)
	defer rt.Close()
	if err := rt.Run(ctx); err != nil {
		if errors.Is(err, agentruntime.ErrRestartSolomon) {
			multiline.EnsureCookedTTY()
			return
		}
		fmt.Fprintln(os.Stderr, err)
		logging.Log(logging.ERROR_LOG_LEVEL, "repl run failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		os.Exit(1)
	}
}

func runTemplatesInstall() {
	logging.LogInit(logging.INFO_LOG_LEVEL)
	if err := config.EnsureDefaultFile(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var readLine func(string) (string, error)
	if fi, err := os.Stdin.Stat(); err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
		readLine = func(p string) (string, error) {
			fmt.Fprint(os.Stdout, p)
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if err != nil {
				return "", err
			}
			return strings.TrimRight(line, "\r\n"), nil
		}
	}
	if err := prompt.InstallTemplates(cfg, os.Stdout, readLine); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

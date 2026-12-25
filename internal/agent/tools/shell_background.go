package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/portrelay"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt/shellutils"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge"
)

const (
	portWait         = 20 * time.Second
	earlyExitWait    = time.Second
	startOutputLines = 20
)

type backgroundShell struct {
	command   string
	intent    string
	ports     []int
	host      bool
	filePaths []string
}

func backgroundOptions(raw map[string]json.RawMessage) (bool, []int, error) {
	var background bool
	var ports []int
	if value, ok := raw["run_in_background"]; ok {
		if err := json.Unmarshal(value, &background); err != nil {
			return false, nil, fmt.Errorf("run_in_background: %w", err)
		}
	}
	if value, ok := raw["ports"]; ok {
		if err := json.Unmarshal(value, &ports); err != nil {
			return false, nil, fmt.Errorf("ports: %w", err)
		}
	}
	if !background && len(ports) > 0 {
		return false, nil, fmt.Errorf("ports need a background command; use sdk.StartShell")
	}
	return background, ports, nil
}

func chatSandbox(env *Env) string {
	return env.ProjHex + "\x00" + runsChatID(env) + "\x00" + env.ProjRoot
}

func withChatPorts(ctx context.Context, env *Env) context.Context {
	ctx = isolation.JoinChatSandbox(ctx, chatSandbox(env))
	if routes := runs.Default.Routes(env.ProjHex, runsChatID(env)); len(routes) > 0 {
		ctx = portrelay.With(ctx, portrelay.Access{Routes: routes})
	}
	return ctx
}

func startBackgroundShell(ctx context.Context, env *Env, shell backgroundShell) (any, error) {
	if env.ActivateInstructionsFromShellCommand != nil {
		env.ActivateInstructionsFromShellCommand(shell.command)
	}
	direct, err := webbridge.CheckDirectProtocols(ctx, shell.command)
	if err != nil {
		return nil, err
	}
	routes := runs.Default.Routes(env.ProjHex, runsChatID(env))
	server, err := portrelay.Open(shell.ports)
	if err != nil {
		return nil, err
	}
	owner := env.Agent
	if env.Launcher.ID != "" {
		owner = env.Launcher
	}
	life, cancel := context.WithCancelCause(approvalwait.Detach(context.WithoutCancel(ctx)))
	life = webaccess.WithBackground(life, func() bool { return true })
	run, err := runs.Default.Start(runs.Spec{
		Kind: runs.Shell, ProjectID: env.ProjHex, ChatID: runsChatID(env), Intent: shell.intent, Command: shell.command,
		Ports: shell.ports, Server: server, Owner: owner, Background: true,
	}, cancel)
	if err != nil {
		cancel(err)
		server.Close()
		return nil, err
	}
	life, leaveSandbox := isolation.ServeInChatSandbox(life, chatSandbox(env))
	life = portrelay.With(life, portrelay.Access{Server: server, Routes: routes})
	if direct {
		life = webbridge.WithDirectApproved(life)
	}
	go func() {
		select {
		case err := <-server.Broken():
			cancel(err)
		case <-life.Done():
		}
	}()
	stopWithCall := context.AfterFunc(ctx, func() { cancel(context.Cause(ctx)) })
	finish := func(outcome runs.Outcome) {
		server.Close()
		if runtime.GOOS != "windows" {
			if open := server.LeftOpen(); len(open) > 0 {
				outcome.Reason = strings.TrimPrefix(outcome.Reason+fmt.Sprintf("; ports %v are still open: a process that detached itself from the command is still running", open), "; ")
			}
		}
		leaveSandbox()
		run.Finish(outcome)
		cancel(nil)
	}
	if env.WatchProcessChanges != nil {
		env.WatchProcessChanges()
	}
	process, err := launchBackground(life, env, run, shell)
	if err != nil {
		stopWithCall()
		run.MarkTold()
		finish(runs.Outcome{Status: runs.StatusFailed, Reason: err.Error()})
		return nil, err
	}
	go func() {
		outcome := process.wait(life)
		finish(outcome)
	}()
	result, err := awaitBackgroundStart(ctx, run, server, shell)
	if !stopWithCall() && ctx.Err() != nil {
		run.MarkTold()
		return nil, ctx.Err()
	}
	return result, err
}

type backgroundProcess struct {
	cmd     *exec.Cmd
	cleanup []func()
}

func (p *backgroundProcess) close() {
	for _, cleanup := range p.cleanup {
		cleanup()
	}
}

func launchBackground(ctx context.Context, env *Env, run *runs.Run, shell backgroundShell) (_ *backgroundProcess, err error) {
	dir := env.ProjRoot
	if absolute, err := filepath.Abs(dir); err == nil {
		dir = absolute
	}
	cmd := newShellCommand(ctx, dir, shell.command, shellutils.ModelShell())
	process := &backgroundProcess{cmd: cmd}
	defer func() {
		if err != nil {
			process.close()
		}
	}()
	closeSandbox, err := isolation.PrepareShell(ctx, cmd, shell.host, shell.filePaths)
	if err != nil {
		return nil, err
	}
	process.cleanup = append(process.cleanup, closeSandbox)
	killTree, err := isolation.OwnTree(cmd)
	if err != nil {
		return nil, err
	}
	process.cleanup = append([]func(){killTree}, process.cleanup...)
	cmd.Stdout, cmd.Stderr = run.Log, run.Log
	if err := isolation.Start(cmd); err != nil {
		return nil, fmt.Errorf("start the background command: %w", err)
	}
	run.SetProcess(cmd.Process.Pid)
	return process, nil
}

func (p *backgroundProcess) wait(ctx context.Context) runs.Outcome {
	started := time.Now()
	err := p.cmd.Wait()
	logging.ProcessFinished(ctx, p.cmd, "tool.shell.background", started, err)
	p.close()
	if ctx.Err() != nil {
		return runs.Outcome{Status: runs.StatusStopped, Reason: context.Cause(ctx).Error()}
	}
	outcome := runs.Outcome{Status: runs.StatusDone}
	if p.cmd.ProcessState != nil {
		exit := p.cmd.ProcessState.ExitCode()
		outcome.Exit = &exit
		if exit != 0 {
			outcome.Status, outcome.Reason = runs.StatusFailed, fmt.Sprintf("exit code %d", exit)
		}
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		outcome.Reason = "the command itself ended and what it left in the background was closed; keep the process in the foreground of the command"
	} else if err != nil && !errors.As(err, new(*exec.ExitError)) {
		outcome.Status, outcome.Reason = runs.StatusFailed, err.Error()
	}
	return outcome
}

func awaitBackgroundStart(ctx context.Context, run *runs.Run, server *portrelay.Server, shell backgroundShell) (any, error) {
	limit := earlyExitWait
	if len(shell.ports) > 0 {
		limit = portWait
	}
	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	ready := make(chan error, 1)
	if len(shell.ports) > 0 {
		go func() { ready <- server.WaitReady(wait) }()
	}
	var portErr error
	select {
	case <-run.Done():
	case portErr = <-ready:
		if errors.Is(portErr, portrelay.ErrClosed) {
			<-run.Done()
		}
	case <-wait.Done():
		portErr = wait.Err()
	}
	info := run.Info()
	output := ""
	if lines, err := run.Log.Tail("", startOutputLines, false, ""); err == nil {
		output = lines.Text
	}
	if info.Status != runs.StatusRunning && (info.Status != runs.StatusDone || len(shell.ports) > 0) {
		run.MarkTold()
		reason := info.Reason
		if reason == "" {
			reason = "the command ended"
		}
		if runtime.GOOS == "darwin" && !shell.host && len(shell.ports) > 0 {
			reason += fmt.Sprintf("; the command can listen only on localhost and on the declared ports %v", shell.ports)
		}
		return nil, fmt.Errorf("the background command stopped right away (%s): %s", reason, strings.TrimSpace(output))
	}
	result := map[string]any{"exit": 0, "intent": shell.intent, "runId": run.ID, "status": info.Status, "output": output}
	if info.Status != runs.StatusRunning {
		run.MarkTold()
	}
	if len(shell.ports) > 0 {
		var urls []string
		for _, port := range shell.ports {
			urls = append(urls, fmt.Sprintf("http://localhost:%d", port))
		}
		result["urls"] = urls
		if errors.Is(portErr, context.DeadlineExceeded) {
			result["notice"] = fmt.Sprintf("Run %s is running, but not every port of %v is open yet. Read its output with runLogs. The process must listen on localhost.", run.ID, shell.ports)
		} else if portErr != nil {
			result["notice"] = fmt.Sprintf("Run %s: %v", run.ID, portErr)
		}
	}
	return result, nil
}

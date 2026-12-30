package sshclient

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/childproc"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
)

const connectionFailed = 255

type Result struct {
	Exit   int
	Output string
	Error  string
}

func (r *Request) Run(ctx context.Context, route Route, use UseSecret) (Result, error) {
	command, input := r.remote()
	args := slices.Concat(r.flags(route.options), r.target(), []string{command})
	cmd := childproc.CommandContext(ctx, route.program, args...)
	if r.Password+r.Passphrase != "" {
		executable, err := childproc.Executable()
		if err != nil {
			return Result{}, err
		}
		prompt, err := startPrompter(r, route.account(), use)
		if err != nil {
			return Result{}, err
		}
		defer prompt.close()
		cmd.Env = append(cmd.Environ(), prompt.env(executable)...)
	}
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	if r.SudoPassword == "" {
		return r.start(ctx, route, cmd)
	}
	var result Result
	err := use(r.SudoPassword, func(value []byte) error {
		line := append(bytes.Clone(value), '\n')
		defer clear(line)
		cmd.Stdin = bytes.NewReader(line)
		var err error
		result, err = r.start(ctx, route, cmd)
		return err
	})
	return result, err
}

func (r *Request) flags(resolved options) []string {
	flags := []string{"-T", "-x", "-o", "ClearAllForwardings=yes", "-o", "ControlMaster=no", "-o", "PermitLocalCommand=no"}
	if resolved.set("remotecommand") {
		flags = append(flags, "-o", "RemoteCommand=none")
	}
	if !resolved.set("connecttimeout") {
		flags = append(flags, "-o", "ConnectTimeout=20")
	}
	if r.AcceptNewHostKey {
		flags = append(flags, "-o", "StrictHostKeyChecking=accept-new")
	} else if resolved["stricthostkeychecking"] == "ask" {
		flags = append(flags, "-o", "StrictHostKeyChecking=yes")
	}
	if r.Password+r.Passphrase == "" {
		return append(flags, "-o", "BatchMode=yes")
	}
	return append(flags, "-o", "BatchMode=no", "-o", "NumberOfPasswordPrompts=1")
}

func (r Route) account() string {
	host := r.options["hostname"]
	if r.options.set("hostkeyalias") {
		host = r.options["hostkeyalias"]
	}
	return r.options["user"] + "@" + host
}

func (r *Request) start(ctx context.Context, route Route, cmd *exec.Cmd) (Result, error) {
	cmd.WaitDelay = 5 * time.Second
	release, err := isolation.OwnTree(cmd)
	if err != nil {
		return Result{}, err
	}
	defer release()
	started := time.Now()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = isolation.Start(cmd)
	if err == nil {
		err = cmd.Wait()
	}
	logging.ProcessFinished(ctx, cmd, "tool.ssh", started, err)
	result := Result{Output: strings.ToValidUTF8(stdout.String(), "\uFFFD")}
	diagnostic := strings.ToValidUTF8(stderr.String(), "\uFFFD")
	if cmd.ProcessState == nil {
		return Result{}, err
	}
	result.Exit = cmd.ProcessState.ExitCode()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.Error = "Timed out after " + r.Timeout().String() + ". The script may still be running on the host."
	case ctx.Err() != nil:
		return Result{}, ctx.Err()
	case result.Exit == connectionFailed:
		result.Error = r.failure(route, diagnostic)
	}
	if result.Error != "" && diagnostic != "" {
		result.Error += "\n"
	}
	result.Error += diagnostic
	return result, nil
}

func (r *Request) failure(route Route, output string) string {
	text := "The SSH connection failed, or the script itself returned 255."
	switch {
	case strings.Contains(output, "REMOTE HOST IDENTIFICATION HAS CHANGED"):
		text = "The key of the host has changed, which can mean that someone is impersonating it. Tell the user; do not remove the old key yourself."
	case strings.Contains(output, "Host key verification failed"):
		text = "The host is not in known_hosts. If the user expects a new host, repeat with AcceptNewHostKey."
	case strings.Contains(output, "Permission denied (") && len(route.Destinations) > 1 && !strings.Contains(strings.ToLower(output), strings.ToLower(route.account())+": permission denied ("):
		text = "A jump host refused the login. Password and Passphrase are only for the final host: jump hosts need a key that works without them."
	case strings.Contains(output, "Permission denied (") && r.Password != "":
		text = "The host refused the login. The password may be wrong: ask for it again before another attempt."
	case strings.Contains(output, "Permission denied (") && (strings.Contains(output, "password") || strings.Contains(output, "keyboard-interactive")):
		text = "No key was accepted. The host also takes a password: ask for it with sdk.RequestSecret and pass the reference in Password, or in Passphrase when the key is protected by one."
	case strings.Contains(output, "Permission denied ("):
		text = "No key was accepted. If the key is protected by a passphrase, ask for it with sdk.RequestSecret and pass the reference in Passphrase."
	}
	return text
}

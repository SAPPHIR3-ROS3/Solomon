package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sshclient"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webbridge/tunnel"
)

const (
	sshDescription = "Run a script on another computer over SSH, with the OpenSSH client, configuration, keys and agent of the user. Host is a name from ~/.ssh/config or user@host. Script is sent as it is: write it in clear text on several lines, never encoded, because the user reads it before approving. It runs with sh; set Shell to bash, or to powershell or pwsh for a Windows host. It has no terminal and no input, so use non-interactive options. " +
		"When keys are not enough, get a reference from sdk.RequestSecret and pass it in Password (login), Passphrase (private key) or SudoPassword, which runs the whole script as root; the same reference can serve more than one. Never write a password in Script. " +
		"Identity is the path of a private key. AcceptNewHostKey trusts the key of a host seen for the first time; a changed key is always refused. TimeoutSeconds defaults to 120. " +
		"A script that ends with another code than 0 is not an error: check Exit. Output contains stdout; Error contains stderr and any SSH diagnostics, even on success. Exit 255 usually means that the connection failed, and Error explains it. It runs on the host: it needs Usage Ask for execution or Full, and Web approval for the destination. Works in background scripts and in sdk.Parallel."
	sshSDK = "SSH(req SSHRequest, intent string) (SSHResult, error); SSHRequest{Host, Script, Shell string; Port int; Identity, Password, Passphrase, SudoPassword string; AcceptNewHostKey bool; TimeoutSeconds int}; SSHResult{Exit int; Output, Error string}"
)

func execSSH(ctx context.Context, env *Env, inv tooling.Invocation) (any, error) {
	var request sshclient.Request
	if err := json.Unmarshal(inv.Args, &request); err != nil {
		return nil, err
	}
	fail := func(err error) (any, error) { return nil, fmt.Errorf("ssh: %w", err) }
	if err := request.Validate(); err != nil {
		return fail(err)
	}
	intent, _ := tooling.ToolIntent(inv.Args)
	if strings.TrimSpace(intent) == "" {
		return fail(errors.New("intent must be a non-empty brief phrase"))
	}
	if err := checkSSHPaths(env, &request); err != nil {
		return fail(err)
	}
	for _, reference := range request.Secrets() {
		if env.UseSecret == nil {
			return fail(secretrequest.ErrNoSurface)
		}
		if err := env.UseSecret(reference, func([]byte) error { return nil }); err != nil {
			return fail(err)
		}
	}
	arguments, err := json.Marshal(map[string]any{"command": request.Text(), "host": request.HostName(), "intent": intent})
	if err != nil {
		return nil, err
	}
	if err := usage.Check(ctx, withParentTool(env, usage.Request{Tool: inv.Name, Arguments: arguments, ToolCallID: inv.ToolCallID, Host: true})); err != nil {
		return fail(err)
	}
	route, err := request.Resolve(ctx)
	if err != nil {
		return fail(err)
	}
	for _, destination := range route.Destinations {
		if err := tunnel.Allowed(ctx, "tcp", destination); err != nil {
			return fail(err)
		}
	}
	limited, cancel := context.WithTimeout(ctx, request.Timeout())
	defer cancel()
	result, err := request.Run(limited, route, env.UseSecret)
	if err != nil {
		return fail(err)
	}
	value := map[string]any{"exit": result.Exit, "output": result.Output, "intent": intent}
	if result.Error != "" {
		value["error"] = result.Error
	}
	return value, nil
}

func checkSSHPaths(env *Env, request *sshclient.Request) error {
	if err := checkProtectedCommand(env.ProjRoot, request.Script, ShellFileChangePaths(env.ProjRoot, request.Script)); err != nil {
		return err
	}
	if request.Identity == "" {
		return nil
	}
	if rest, ok := strings.CutPrefix(request.Identity, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		request.Identity = filepath.Join(home, rest)
	}
	path, err := absoluteProjectPath(env.ProjRoot, request.Identity)
	if err != nil {
		return err
	}
	request.Identity = path
	return currentProtectedConfig().check(path, false)
}

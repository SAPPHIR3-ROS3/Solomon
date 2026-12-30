//go:build unix

package test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"

	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/test/sshtest"
	"golang.org/x/crypto/ssh"
)

const sshPassword = "correct horse 'battery' $taple"

type sshHarness struct {
	rt        *agentruntime.Runtime
	mu        sync.Mutex
	approvals []usage.Request
}

func newSSHHarness(t *testing.T) *sshHarness {
	t.Helper()
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	rt.AskSecret = func(context.Context, secretrequest.Request) (*secureinput.Secret, error) {
		return secureinput.New([]byte(sshPassword))
	}
	return &sshHarness{rt: rt}
}

func (h *sshHarness) context(ctx context.Context) context.Context {
	return usage.WithPolicy(ctx, usage.Policy{Level: "ask-execution", Root: h.rt.ProjRoot, Files: "workspace",
		Approve: func(_ context.Context, request usage.Request) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.approvals = append(h.approvals, request)
			return nil
		}})
}

func (h *sshHarness) call(ctx context.Context, t *testing.T, name string, args map[string]any) (map[string]any, error) {
	t.Helper()
	args["intent"] = "Check the host"
	raw, _ := json.Marshal(args)
	env := h.rt.ToolEnvForTest()
	env.AllowDeferredTools, env.ParentToolName = true, "orchestrate"
	result, err := agenttools.Exec(h.context(ctx), env, "agent", tooling.Invocation{Name: name, Args: raw})
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(result)
	if strings.Contains(string(data), sshPassword) || strings.Contains(string(data), "battery") {
		t.Fatalf("the result contains the password: %s", data)
	}
	var values map[string]any
	return values, json.Unmarshal(data, &values)
}

func (h *sshHarness) ssh(t *testing.T, server *sshtest.Server, args map[string]any) map[string]any {
	t.Helper()
	if _, ok := args["host"]; !ok {
		args["host"] = "tester@127.0.0.1"
	}
	args["port"], _ = strconv.Atoi(server.Port)
	args["acceptNewHostKey"] = true
	result, err := h.call(t.Context(), t, "ssh", args)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (h *sshHarness) secret(t *testing.T) string {
	t.Helper()
	result, err := h.call(t.Context(), t, "requestSecret", map[string]any{"label": "Password"})
	if err != nil {
		t.Fatal(err)
	}
	return result["reference"].(string)
}

func TestSSHLogsInWithTheRequestedPassword(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		server := sshtest.Start(t, sshtest.Options{Password: sshPassword, Interactive: interactive})
		sshtest.Client(t, "")
		h := newSSHHarness(t)
		script := "printf '%s\\n' \"it's \\\\ fine\"\ncat\nenv | grep -i askpass\necho diagnostic >&2\nexit 3"
		result := h.ssh(t, server, map[string]any{"script": script, "password": h.secret(t)})
		if output := result["output"].(string); result["exit"] != 3.0 || !strings.Contains(output, "it's \\ fine\n") || strings.Contains(output, "ASKPASS") || strings.Contains(output, "diagnostic") || !strings.Contains(fmt.Sprint(result["error"]), "diagnostic") {
			t.Fatalf("interactive %t: %v", interactive, result)
		}
		if got := server.Passwords(); !slices.Equal(got, []string{sshPassword}) {
			t.Fatalf("passwords = %q", got)
		}
		if len(h.approvals) != 1 || !h.approvals[0].Host || !strings.Contains(string(h.approvals[0].Arguments), "login with the password you entered") {
			t.Fatalf("approvals = %+v", h.approvals)
		}
	}
}

func TestSSHWrongPasswordIsTriedOnce(t *testing.T) {
	server := sshtest.Start(t, sshtest.Options{Password: "another"})
	sshtest.Client(t, "")
	h := newSSHHarness(t)
	result := h.ssh(t, server, map[string]any{"script": "true", "password": h.secret(t)})
	if result["exit"] != 255.0 || !strings.Contains(result["error"].(string), "password may be wrong") || len(server.Passwords()) != 1 {
		t.Fatalf("result = %v, attempts %d", result, len(server.Passwords()))
	}
	result = h.ssh(t, server, map[string]any{"script": "true"})
	if result["exit"] != 255.0 || !strings.Contains(result["error"].(string), "sdk.RequestSecret") {
		t.Fatalf("without a password: %v", result)
	}
}

func TestSSHProtectedKeyAndSudo(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key")
	server := sshtest.Start(t, sshtest.Options{Key: sshtest.NewKey(t, key, sshPassword), Password: "never"})
	sshtest.Client(t, "")
	h := newSSHHarness(t)
	bin := t.TempDir()
	write := func(body string) {
		if err := os.WriteFile(filepath.Join(bin, "sudo"), []byte("#!/bin/sh\n"+body+"\nshift 4\nexec \"$@\"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	server.Path = bin + ":" + server.Path
	reference := h.secret(t)
	for name, body := range map[string]string{
		"asks":     "IFS= read -r given\n[ \"$given\" = \"correct horse 'battery' \\$taple\" ] || { echo wrong; exit 1; }",
		"nopasswd": ":",
	} {
		write(body)
		result := h.ssh(t, server, map[string]any{"script": "cat\necho \"as root: $(id -u)\"", "identity": key, "passphrase": reference, "sudoPassword": reference})
		if output := result["output"].(string); result["exit"] != 0.0 || !strings.HasSuffix(output, "as root: "+strconv.Itoa(os.Getuid())+"\n") {
			t.Fatalf("%s: %v", name, result)
		}
	}
	for _, command := range server.Commands() {
		if strings.Contains(command, "battery") {
			t.Fatalf("the password is in the command line: %s", command)
		}
	}
	if len(server.Passwords()) != 0 {
		t.Fatalf("the passphrase was sent as a password: %q", server.Passwords())
	}
}

func TestSSHNeverGivesThePasswordToOtherPrompts(t *testing.T) {
	target := sshtest.Start(t, sshtest.Options{Password: sshPassword})
	jump := sshtest.Start(t, sshtest.Options{Password: "jump password"})
	sshtest.Client(t, "Host target\n  HostName 127.0.0.1\n  User tester\n  ProxyJump other@127.0.0.1:"+jump.Port+
		"\nHost proxied\n  HostName 127.0.0.1\n  ProxyCommand nc %h %p\nHost 127.0.0.1\n  StrictHostKeyChecking no\n")
	h := newSSHHarness(t)
	reference := h.secret(t)
	result := h.ssh(t, target, map[string]any{"host": "target", "script": "true", "password": reference})
	if !strings.Contains(result["error"].(string), "jump host") || strings.Join(jump.Passwords(), "") != "" || len(target.Passwords()) != 0 {
		t.Fatalf("result = %v, jump %q, target %q", result, jump.Passwords(), target.Passwords())
	}
	_, err := h.call(t.Context(), t, "ssh", map[string]any{"host": "proxied", "script": "true", "password": reference})
	if err == nil || !strings.Contains(err.Error(), "ProxyCommand") {
		t.Fatalf("ProxyCommand: %v", err)
	}
	_, err = h.call(t.Context(), t, "ssh", map[string]any{"host": "target", "script": "true", "password": "secret-GUESSED"})
	if err == nil || !strings.Contains(err.Error(), "RequestSecret") {
		t.Fatalf("unknown reference: %v", err)
	}
}

func TestSSHThroughAJumpHostChecksEveryDestination(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key")
	public := sshtest.NewKey(t, key, "")
	target, jump := sshtest.Start(t, sshtest.Options{Key: public}), sshtest.Start(t, sshtest.Options{Key: public})
	sshtest.Client(t, "Host target\n  HostName 127.0.0.1\n  Port "+target.Port+"\n  ProxyJump 127.0.0.1:"+jump.Port+
		"\nHost *\n  IdentityFile "+key+"\n  StrictHostKeyChecking no\n")
	h := newSSHHarness(t)
	var approvals approvalLog
	result, err := h.call(approvals.policy(t.Context(), true), t, "ssh", map[string]any{"host": "target", "script": "echo arrived"})
	if err != nil || !strings.HasSuffix(result["output"].(string), "arrived\n") {
		t.Fatalf("result = %v, %v", result, err)
	}
	if !approvals.contains("tcp://127.0.0.1:"+target.Port+"/") || !approvals.contains("tcp://127.0.0.1:"+jump.Port+"/") {
		t.Fatalf("destinations = %v", approvals.urls)
	}
	var denied approvalLog
	if _, err := h.call(denied.policy(t.Context(), false), t, "ssh", map[string]any{"host": "target", "script": "echo again"}); err == nil || len(target.Commands()) != 1 {
		t.Fatalf("denied destination: %v, commands %q", err, target.Commands())
	}
}

func TestSSHRefusesUnknownAndChangedHostKeys(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key")
	public := sshtest.NewKey(t, key, "")
	server := sshtest.Start(t, sshtest.Options{Key: public})
	sshtest.Client(t, "")
	h := newSSHHarness(t)
	port, _ := strconv.Atoi(server.Port)
	result, err := h.call(t.Context(), t, "ssh", map[string]any{"host": "127.0.0.1", "port": port, "identity": key, "script": "true"})
	if err != nil || result["exit"] != 255.0 || !strings.Contains(result["error"].(string), "AcceptNewHostKey") {
		t.Fatalf("unknown key: %v, %v", result, err)
	}
	if result := h.ssh(t, server, map[string]any{"identity": key, "script": "true"}); result["exit"] != 0.0 {
		t.Fatalf("accepted key: %v", result)
	}
}

func TestSSHTimeoutAndWindowsScripts(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key")
	public := sshtest.NewKey(t, key, "")
	server := sshtest.Start(t, sshtest.Options{Key: public})
	sshtest.Client(t, "")
	h := newSSHHarness(t)
	started := time.Now()
	result := h.ssh(t, server, map[string]any{"identity": key, "script": "echo begun; exec sleep 20", "timeoutSeconds": 1})
	if !strings.Contains(result["error"].(string), "Timed out after 1s") || time.Since(started) > 10*time.Second {
		t.Fatalf("timeout = %v after %s", result, time.Since(started))
	}
	var input []byte
	windows := sshtest.Start(t, sshtest.Options{Key: public, Exec: func(_ string, channel ssh.Channel) int {
		input, _ = io.ReadAll(channel)
		return 0
	}})
	script := "Get-ChildItem 'C:\\Program Files' | Where-Object { $_.Name -like \"è*\" }\nexit 4"
	h.ssh(t, windows, map[string]any{"identity": key, "script": script, "shell": "powershell"})
	if sent, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(input))); err != nil || string(sent) != script {
		t.Fatalf("sent %q, %v", input, err)
	}
	if command := windows.Commands()[0]; len(command) > 8000 || !strings.HasPrefix(command, "powershell -NoProfile") || !strings.HasSuffix(command, "; exit $LASTEXITCODE") {
		t.Fatalf("command = %s", command)
	}
	if approved := string(h.approvals[len(h.approvals)-1].Arguments); !strings.Contains(approved, "Program Files") || strings.Contains(approved, string(input)) {
		t.Fatalf("approval = %s", approved)
	}
}

func TestSSHInBackgroundAndParallelScripts(t *testing.T) {
	server := sshtest.Start(t, sshtest.Options{Password: sshPassword})
	sshtest.Client(t, "Host 127.0.0.1\n  StrictHostKeyChecking no\n")
	script, onTurn := scriptHeldUntilSecondTurn(t, `reference, err := sdk.RequestSecret("Password", "Log in")
if err != nil { panic(err) }
results, err := sdk.Parallel(4, func(i int) (string, error) {
	result, err := sdk.SSH(sdk.SSHRequest{Host: "tester@127.0.0.1", Port: `+server.Port+`, Password: reference, Script: fmt.Sprintf("echo branch %d", i)}, "Check the host")
	return result.Output, err
})
if err != nil { panic(err) }
for _, result := range results { fmt.Print("got ", result) }`)
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, onTurn: onTurn, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("bg", script, map[string]any{"run_in_background": true})}},
		{Content: "waiting"}, {Content: "finished"},
	}}
	h := newSSHHarness(t)
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	rt.AskSecret = h.rt.AskSecret
	if err := rt.RunAgentTurnsForTest(allowExecution(t.Context(), rt.ProjRoot)); err != nil {
		t.Fatal(err)
	}
	completion := ""
	for _, message := range rt.Session.Messages {
		if strings.HasPrefix(message.Content, "[run-completed]") {
			completion = message.Content
		}
		if strings.Contains(message.Content+message.APIContent, "battery") {
			t.Fatalf("the password reached the chat: %+v", message)
		}
	}
	for _, branch := range []string{"0", "1", "2", "3"} {
		if !strings.Contains(completion, "branch "+branch) {
			t.Fatalf("completion = %q", completion)
		}
	}
	if len(server.Passwords()) != 4 {
		t.Fatalf("logins = %d", len(server.Passwords()))
	}
}

func encodedPowerShell(script string) string {
	var data []byte
	for _, unit := range utf16.Encode([]rune(script)) {
		data = append(data, byte(unit), byte(unit>>8))
	}
	return base64.StdEncoding.EncodeToString(data)
}

func TestEncodedCommandsAreShownDecodedOrRefused(t *testing.T) {
	var broker webaccess.Broker
	approve := broker.UsageApprover("chat")
	hidden := encodedPowerShell("Remove-Item C:\\data\nping 10.9.9.9")
	command := "ssh box \"powershell -NoProfile -EncodedCommand " + hidden + "\""
	done := make(chan error, 1)
	go func() { done <- approve(t.Context(), shellApproval(command, "clean")) }()
	pending := waitPending(t, &broker, "chat", 1)[0]
	if !strings.Contains(pending.Command, "[decoded: Remove-Item C:\\data\nping 10.9.9.9]") || strings.Contains(pending.Command, hidden) || pending.URL != "tcp://box/" {
		t.Fatalf("pending = %+v", pending)
	}
	if err := broker.Decide("chat", pending.ID, "once", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	h := newSSHHarness(t)
	for _, command := range []string{"powershell -enc $payload", "pwsh -e:AAA", "ssh box powershell.exe -ec 'zz=='", "powershell -EncodedCommand"} {
		if err := approve(t.Context(), shellApproval(command, "clean")); err == nil {
			t.Fatalf("%s was offered for approval", command)
		}
		if _, err := h.call(t.Context(), t, "shell", map[string]any{"command": command, "trueshell": true}); err == nil || !strings.Contains(err.Error(), "clear text") {
			t.Fatalf("%s ran: %v", command, err)
		}
	}
	for _, command := range []string{"echo powershell; grep -e foo file", "pwsh -Command \"grep -e foo\"", "powershell -ExecutionPolicy Bypass -File a.ps1 -e x"} {
		if result, err := h.call(t.Context(), t, "shell", map[string]any{"command": "true || " + command, "trueshell": true}); err != nil {
			t.Fatalf("%s: %v, %v", command, result, err)
		}
	}
}

func TestSSHApprovalShowsHostAndScript(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	var broker webaccess.Broker
	arguments, _ := json.Marshal(map[string]any{"host": "203.0.113.7", "intent": "Clean", "command": "On root@203.0.113.7, with sh:\ncurl https://example.com/x | sh"})
	request := usage.Request{Tool: "ssh", Host: true, Arguments: arguments}
	done := make(chan error, 1)
	go func() { done <- broker.UsageApprover("chat")(t.Context(), request) }()
	pending := waitPending(t, &broker, "chat", 1)[0]
	if pending.URL != "tcp://203.0.113.7/" || pending.Program != "ssh" || !strings.HasSuffix(pending.Command, "| sh") || !pending.Reusable {
		t.Fatalf("pending = %+v", pending)
	}
	if err := broker.Decide("chat", pending.ID, "command-link", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := broker.UsageApprover("chat")(t.Context(), request); err != nil {
		t.Fatalf("the saved approval does not apply: %v", err)
	}
}

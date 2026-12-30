package test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime/repl"
	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secretrequest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const secretRequestChildEnv = "SOLOMON_TEST_SECRET_REQUEST_CHILD"

type secretNoticeWriter struct {
	io.Writer
	pending    func() bool
	answerable chan bool
}

func (w secretNoticeWriter) Write(data []byte) (int, error) {
	if strings.Contains(string(data), "to enter it.") {
		w.answerable <- w.pending()
	}
	return w.Writer.Write(data)
}

func TestTerminalChatAsksForASecret(t *testing.T) {
	master, terminal := openTestTerminal(t)
	child := exec.Command(os.Args[0], "-test.run=^TestSecretRequestChild$")
	child.Env = append(os.Environ(), secretRequestChildEnv+"=1")
	child.Stdin, child.Stdout, child.Stderr = terminal, terminal, terminal
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	const prompt = "Password for root@server (the model never sees it): "
	screen := readScreenUntil(t, master, prompt)
	if !strings.Contains(screen, "Restart nginx") {
		t.Fatalf("screen = %q", screen)
	}
	typeKeys(t, master, requestedSecret+"\r")
	screen += readScreenUntil(t, master, prompt)
	typeKeys(t, master, "\r")
	screen += readScreenUntil(t, master, prompt)
	typeKeys(t, master, "half\x03")
	screen += readScreenUntil(t, master, prompt)
	typeKeys(t, master, requestedSecret+"\r")
	screen += readScreenUntil(t, master, "child done")
	if !strings.Contains(screen, "No password is being asked for.") || strings.Contains(screen, "hunter2") || strings.Contains(screen, "half") {
		t.Fatalf("screen = %q", screen)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestSecretRequestChild(t *testing.T) {
	if os.Getenv(secretRequestChildEnv) == "" {
		t.Skip("helper process")
	}
	rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
	rl, _, err := repl.NewReadline("> ")
	if err != nil || rl == nil {
		t.Fatal("no readline:", err)
	}
	rt.RL, rt.Out = rl, os.Stdout
	env := rt.ToolEnvForTest()
	env.AllowDeferredTools = true
	raw, _ := json.Marshal(map[string]string{"label": "Password for root@server", "intent": "Restart nginx"})
	call := tooling.Invocation{Name: "requestSecret", Args: raw}

	result, err := agenttools.Exec(t.Context(), env, "agent", call)
	if err != nil {
		t.Fatal(err)
	}
	reference := result.(map[string]string)["reference"]
	if err := secretrequest.Held.Use(rt.ProjHex+"\x00"+rt.Session.ID, reference, func(value []byte) error {
		if string(value) != requestedSecret {
			return fmt.Errorf("%d bytes", len(value))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, how := range []string{"empty", "ctrl+c"} {
		if _, err := agenttools.Exec(t.Context(), env, "agent", call); !errors.Is(err, secretrequest.ErrDeclined) {
			t.Fatalf("%s: %v", how, err)
		}
	}
	notice := secretNoticeWriter{os.Stdout, rt.SecretPending, make(chan bool, 1)}
	rt.Out = notice
	background := webaccess.WithBackground(t.Context(), func() bool { return true })
	waiting := make(chan error, 1)
	go func() {
		_, err := agenttools.Exec(background, env, "agent", call)
		waiting <- err
	}()
	if !<-notice.answerable {
		t.Fatal("the notice was shown before /password could answer it")
	}
	if err := rt.HandleSlashForTest(t.Context(), "/password"); err != nil {
		t.Fatal(err)
	}
	if err := <-waiting; err != nil {
		t.Fatal(err)
	}
	if err := rt.HandleSlashForTest(t.Context(), "/password"); err != nil {
		t.Fatal(err)
	}
	fmt.Println("child done")
}

func TestBackgroundScriptWaitsForThePasswordCommand(t *testing.T) {
	master, terminal := openTestTerminal(t)
	child := exec.Command(os.Args[0], "-test.run=^TestBackgroundSecretChild$")
	child.Env = append(os.Environ(), secretRequestChildEnv+"=1", "TERM=xterm")
	child.Stdin, child.Stdout, child.Stderr = terminal, terminal, terminal
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	const prompt = "Password for root@server (the model never sees it): "
	screen := readScreenUntil(t, master, "to enter it.")
	if !strings.Contains(screen, "🔒") || !strings.Contains(screen, "Restart nginx") || strings.Contains(screen, prompt) {
		t.Fatalf("notice = %q", screen)
	}
	typeKeys(t, master, "stray keys")
	typeKeys(t, master, "/")
	readScreenUntil(t, master, "/password")
	typeKeys(t, master, "\r")
	readScreenUntil(t, master, prompt)
	typeKeys(t, master, requestedSecret+"\r")
	if screen := readScreenUntil(t, master, "child done"); strings.Contains(screen, "hunter2") || strings.Contains(screen, "FAIL") {
		t.Fatalf("screen = %q", screen)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestBackgroundSecretChild(t *testing.T) {
	if os.Getenv(secretRequestChildEnv) == "" {
		t.Skip("helper process")
	}
	script := "reference, err := sdk.RequestSecret(\"Password for root@server\", \"Restart nginx\")\nfmt.Println(\"given\", reference, err)"
	backend := &turnScriptBackend{protocol: llm.ProtocolOpenAI, turns: []llm.AssistantTurnResult{
		{ToolCalls: []llm.AssistantToolCall{scriptCall("bg", script, map[string]any{"run_in_background": true})}},
		{Content: "waiting"}, {Content: "finished"},
	}}
	rt := newTurnLoopRuntime(t, backend, nil, nil)
	rl, _, err := repl.NewReadline("> ")
	if err != nil || rl == nil {
		t.Fatal("no readline:", err)
	}
	rt.RL, rt.Out = rl, os.Stdout
	if err := rt.RunAgentTurnsForTest(t.Context()); err != nil {
		t.Fatal(err)
	}
	reference := ""
	for _, message := range rt.Session.Messages {
		if _, rest, found := strings.Cut(message.Content, "given "); found && strings.HasPrefix(message.Content, "[run-completed]") {
			reference = strings.Fields(rest)[0]
		}
	}
	if err := secretrequest.Held.Use(rt.ProjHex+"\x00"+rt.Session.ID, reference, func(value []byte) error {
		if string(value) != requestedSecret {
			return fmt.Errorf("%d bytes", len(value))
		}
		return nil
	}); err != nil {
		t.Fatal(reference, err)
	}
	fmt.Println("child done")
}

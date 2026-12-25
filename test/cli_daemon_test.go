package test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

// cliHome gives commands under test a Solomon home and a daemon of their own.
func cliHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	setSolomonHome(t, home)
	t.Setenv("SOLOMON_SERVER_PORT", strconv.Itoa(freeServerPortForTest(t)))
	t.Setenv("SOLOMON_SERVER_HOST", "127.0.0.1")
	t.Setenv("SOLOMON_MCP_CONFIG", filepath.Join(home, "mcp.json"))
	if err := os.WriteFile(filepath.Join(home, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopCLIDaemon(t) })
	return home
}

func stopCLIDaemon(t *testing.T) {
	t.Helper()
	state, err := serverruntime.LoadState()
	if err != nil {
		return
	}
	response, err := http.Post(state.URL+"/_solomon/stop", "application/json", nil)
	if err != nil {
		return
	}
	_ = response.Body.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := serverruntime.WaitForShutdown(ctx); err != nil {
		t.Error("daemon did not stop:", err)
	}
}

func answeringProvider(t *testing.T, answer string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"object":"list","data":[{"id":"test-model","object":"model"}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []any{
			map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": answer}},
			map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"},
		} {
			data, _ := json.Marshal(map[string]any{"id": "chatcmpl-test", "object": "chat.completion.chunk", "created": 1, "model": "test-model", "choices": []any{choice}})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return server
}

func runSolomon(t *testing.T, directory string, input string, environment []string, args ...string) (string, string, int) {
	t.Helper()
	binary := acpBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	command.Env = append(os.Environ(), environment...)
	command.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), command.ProcessState.ExitCode()
}

func TestExecRunsInTheDaemon(t *testing.T) {
	cliHome(t)
	provider := answeringProvider(t, "EXEC_OK")
	environment := []string{"OPENAI_BASE_URL=" + provider.URL + "/v1", "OPENAI_API_KEY=test-key", "MODEL_ID=test-model"}
	directory := t.TempDir()

	stdout, stderr, code := runSolomon(t, directory, "", environment, "exec", "--jsonl", "say", "ok")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	types := []string{}
	lines := bufio.NewScanner(strings.NewReader(stdout))
	for lines.Scan() {
		var event map[string]any
		if err := json.Unmarshal(lines.Bytes(), &event); err != nil {
			t.Fatalf("%v: %q", err, lines.Text())
		}
		types = append(types, fmt.Sprint(event["type"]))
	}
	if len(types) < 4 || types[0] != "run_start" || types[len(types)-1] != "run_end" {
		t.Fatalf("events: %v", types)
	}
	state, err := serverruntime.LoadRunningState(t.Context())
	if err != nil {
		t.Fatal("exec did not start the daemon:", err)
	}

	stdout, stderr, code = runSolomon(t, directory, "", environment, "temp", "exec", "--json", "say ok")
	var report struct {
		Final     string `json:"final_content"`
		Ephemeral bool   `json:"ephemeral"`
		Events    []any  `json:"events"`
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || code != 0 {
		t.Fatalf("exit %d: %v\n%s\n%s", code, err, stdout, stderr)
	}
	if report.Final != "EXEC_OK" || !report.Ephemeral || len(report.Events) == 0 {
		t.Fatalf("report: %+v", report)
	}
	if again, err := serverruntime.LoadRunningState(t.Context()); err != nil || again.PID != state.PID {
		t.Fatalf("the second command used another daemon: %v %v", again.PID, err)
	}

	_, stderr, code = runSolomon(t, directory, "", nil, "exec", "--json", "say ok")
	if code != 3 || !strings.Contains(stderr, "OPENAI_BASE_URL") {
		t.Fatalf("missing provider: exit %d, %s", code, stderr)
	}
	provider.Close()
	stdout, _, code = runSolomon(t, directory, "", environment, "exec", "--jsonl", "fail")
	if code == 0 || !strings.Contains(stdout, `"exit_code":`+strconv.Itoa(code)) {
		t.Fatalf("failed provider: exit %d\n%s", code, stdout)
	}
}

func TestSkillCommandsRunInTheDaemon(t *testing.T) {
	cliHome(t)
	directory := t.TempDir()
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "---\nname: sample\ndescription: Sample skill\n---\nBody\n")
	}))
	t.Cleanup(page.Close)
	_, stderr, code := runSolomon(t, directory, "", nil, "add", "skill", page.URL+"/sample.md", "sample", "global")
	if code != 1 || !strings.Contains(stderr, "download skill markdown") {
		t.Fatalf("add: exit %d, %s", code, stderr)
	}
	if _, err := serverruntime.LoadRunningState(t.Context()); err != nil {
		t.Fatal("add did not start the daemon:", err)
	}
	_, stderr, code = runSolomon(t, directory, "", nil, "remove", "skill", "missing-skill")
	if code != 1 || stderr == "" {
		t.Fatalf("remove: exit %d, %s", code, stderr)
	}
}

package test

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/openai/openai-go/v3/option"
	"solomon/internal/integrations/claude"
	"solomon/internal/llm"
	"solomon/internal/logging"
)

const channelSidecar = `
import { createServer } from "node:http";
const say = (level, event, fields) => console.log(JSON.stringify({ level, event, ...fields }));
const server = createServer(async (req, res) => {
  let body = "";
  for await (const chunk of req) body += chunk;
  const known = req.headers.authorization === "Bearer " + process.env.SOLOMON_CLAUDE_TOKEN;
  if (req.url === "/v1/conversations/end") say("info", "turn ended", JSON.parse(body));
  if (req.url === "/v1/crash") {
    say("error", "process closed", { chat: "chat-1", error: "exit code 1" });
    process.exit(3);
  }
  res.statusCode = known ? 200 : 401;
  res.end(String(process.pid));
});
process.stdin.on("end", () => { say("info", "goodbye", {}); process.exit(0); });
process.stdin.resume();
server.listen(0, "127.0.0.1", () => {
  const port = server.address().port;
  console.log(JSON.stringify({ port, baseURL: "http://127.0.0.1:" + port + "/v1" }));
});
`

func useChannelSidecar(t *testing.T) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	bin, dir := t.TempDir(), t.TempDir()
	for name, content := range map[string]string{
		filepath.Join(dir, "package.json"):      `{"type":"module"}`,
		filepath.Join(dir, "package-lock.json"): `{}`,
		filepath.Join(dir, "src", "index.ts"):   channelSidecar,
		filepath.Join(bin, "claude"):            "#!/bin/sh\n",
		filepath.Join(bin, "npm"):               "#!/bin/sh\nmkdir -p node_modules/@anthropic-ai/claude-agent-sdk\ntouch node_modules/@anthropic-ai/claude-agent-sdk/package.json\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("SOLOMON_NODE", node)
	t.Setenv("SOLOMON_CLAUDE_SIDECAR_DIR", dir)
}

func requireSidecarLog(t *testing.T, lines []string, parts ...string) {
	t.Helper()
	if !slices.ContainsFunc(lines, func(line string) bool {
		return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(line, part) })
	}) {
		t.Fatalf("no log line with %q in %q", parts, lines)
	}
}

func TestSolomonAndTheClaudeSidecarTellEachOtherWhatHappens(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("fake CLI is a shell script")
	}
	useChannelSidecar(t)
	home := t.TempDir()
	setSolomonHome(t, home)
	logging.LogInit(logging.INFO_LOG_LEVEL)
	if err := logging.Configure(logging.Config{DatabaseHome: home, Dir: filepath.Join(home, "logs"), WriteFile: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logging.Configure(logging.Config{WriteConsole: true}) })
	t.Cleanup(claude.StopForTest)

	base, _, err := claude.Ensure(t.Context(), home)
	if err != nil {
		t.Fatal(err)
	}
	client := llm.NewProviderClient(claude.Reach{Dir: home, Client: http.DefaultClient}, option.WithBaseURL(base), option.WithAPIKey("stale"))
	send := func(path string) string {
		var resp *http.Response
		if err := client.Get(t.Context(), path, nil, &resp); err != nil {
			return ""
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d", path, resp.StatusCode)
		}
		return string(body)
	}
	first := send("/ping")
	claude.EndTurn("chat-1", "stopped")
	send("/crash")
	if second := send("/ping"); first == "" || second == "" || second == first {
		t.Fatalf("first sidecar=%q second=%q", first, second)
	}
	claude.StopForTest()
	claude.EndTurn("chat-1", "finished")
	lines, err := logging.ReadLast(50)
	if err != nil {
		t.Fatal(err)
	}
	requireSidecarLog(t, lines, "Claude sidecar: turn ended", "chat-1", "reason:stopped", "severity:INFO")
	requireSidecarLog(t, lines, "Claude sidecar: process closed", "exit code 1", "severity:ERROR")
	requireSidecarLog(t, lines, "process finished", "claude.sidecar.wait", "exit_code:3")
	requireSidecarLog(t, lines, "Claude sidecar: goodbye")
}

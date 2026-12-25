package test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestACPSessionsContinueAfterTheDaemonRestarts(t *testing.T) {
	binary := acpBinary(t)
	cliHome(t)
	provider := answeringProvider(t, "STILL_HERE")
	root := config.EmptyRoot()
	root.Providers = map[string]*config.Provider{"local": {Name: "local", BaseURL: provider.URL + "/v1", APIKey: "key"}}
	root.Current = config.Current{Provider: "local", Model: "test-model"}
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	command := exec.CommandContext(ctx, binary, "acp")
	command.Env = os.Environ()
	client := startACPProcess(t, command, cancel)
	client.init(t)
	id := client.call(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})["sessionId"].(string)
	ask := func() {
		t.Helper()
		request, answer := client.request(t, "session/prompt", promptParams(id, "hello")), ""
		for {
			message := client.next(t)
			if message["method"] == "session/update" {
				update := message["params"].(map[string]any)["update"].(map[string]any)
				if content, ok := update["content"].(map[string]any); ok && update["sessionUpdate"] == "agent_message_chunk" {
					answer += content["text"].(string)
				}
			}
			if strings.HasPrefix(toString(message["id"]), "solomon-resume-") {
				t.Fatalf("the editor saw an internal message: %v", message)
			}
			if message["id"] == float64(request) {
				if message["error"] != nil || answer != "STILL_HERE" {
					t.Fatalf("answer %q: %v", answer, message)
				}
				return
			}
		}
	}
	ask()
	first, err := serverruntime.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	stopCLIDaemon(t)
	ask()
	if second, err := serverruntime.LoadState(); err != nil || second.PID == first.PID {
		t.Fatalf("daemon after the restart: %+v, %v", second, err)
	}
}

func toString(value any) string {
	text, _ := value.(string)
	return text
}

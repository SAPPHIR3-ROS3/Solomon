package test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestApprovalWaitPausesTimeout(t *testing.T) {
	t.Parallel()
	ctx, cancel := approvalwait.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	child, stop := context.WithCancel(ctx)
	defer stop()
	first, second := approvalwait.Begin(child), approvalwait.Begin(child)
	first()
	time.Sleep(400 * time.Millisecond)
	if err := ctx.Err(); err != nil {
		t.Fatalf("timeout expired during an approval: %v", err)
	}
	second()
	select {
	case <-child.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("timeout did not resume after the approval")
	}
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) || !errors.Is(child.Err(), context.DeadlineExceeded) {
		t.Fatalf("errors = %v, %v", ctx.Err(), child.Err())
	}
}

func TestApprovalWaitTimeoutFollowsCancellation(t *testing.T) {
	t.Parallel()
	parent, stop := context.WithCancel(t.Context())
	ctx, cancel := approvalwait.WithTimeout(parent, time.Minute)
	defer cancel()
	defer approvalwait.Begin(ctx)()
	stop()
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("parent cancellation was not propagated")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("error = %v", ctx.Err())
	}
}

func TestShellTimeoutStartsAfterApproval(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the command uses a POSIX shell")
	}
	setSolomonHome(t, t.TempDir())
	t.Setenv("USER", t.Name())
	for name, timesOut := range map[string]bool{"echo nc": false, "echo nc; sleep 10": true} {
		t.Run(name, func(t *testing.T) {
			var broker webaccess.Broker
			ctx := webaccess.WithPolicy(t.Context(), "ask", broker.Approver("chat"))
			args, err := json.Marshal(map[string]any{"command": name, "intent": "verify shell timing", "timeoutSeconds": 1})
			if err != nil {
				t.Fatal(err)
			}
			type outcome struct {
				result any
				err    error
			}
			done := make(chan outcome, 1)
			go func() {
				result, err := tools.Exec(ctx, &tools.Env{ProjRoot: t.TempDir(), AllowDeferredTools: true, ParentToolName: "orchestrate"}, "agent", tooling.Invocation{Name: "shell", Args: args})
				done <- outcome{result, err}
			}()
			pending := waitForWebApproval(t, &broker, "chat")
			time.Sleep(1300 * time.Millisecond)
			if err := broker.Decide("chat", pending.ID, "once", ""); err != nil {
				t.Fatal(err)
			}
			got := <-done
			if got.err != nil {
				t.Fatal(got.err)
			}
			result, _ := got.result.(map[string]any)
			message, _ := result["shell_error"].(string)
			if output, _ := result["output"].(string); !strings.Contains(output, "nc") || strings.Contains(message, "timed out") != timesOut {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func chatsAwaitingInputForTest(t *testing.T, client *http.Client, serverURL string) []string {
	t.Helper()
	response, err := client.Get(serverURL + "/__solomon/active-agents")
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		AwaitingInput []struct {
			ProjectID string `json:"projectID"`
			ChatID    string `json:"chatID"`
		} `json:"awaitingInput"`
	}
	decodeServerTestJSON(t, response, &payload)
	chats := make([]string, 0, len(payload.AwaitingInput))
	for _, waiting := range payload.AwaitingInput {
		chats = append(chats, waiting.ProjectID+"/"+waiting.ChatID)
	}
	return chats
}

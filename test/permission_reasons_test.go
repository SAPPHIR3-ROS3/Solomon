package test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func TestWebRefusalsNameTheRequestAndItsReason(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	readLogs := diagnosticLogs(t)
	const link = "https://example.test/files/pack.zip?token=secret"

	var broker webaccess.Broker
	ask, waits := webaccess.TrackWaits(webaccess.WithPolicy(t.Context(), "ask-new-links", broker.Approver("chat")))
	done := make(chan error, 1)
	go func() { done <- webaccess.Check(ask, webaccess.Request{URL: link, Method: http.MethodGet}) }()
	pending := waitForWebApproval(t, &broker, "chat")
	if note, blocked := waits.Report(); !blocked || !strings.Contains(note, "had not answered") {
		t.Fatalf("open request: %q %v", note, blocked)
	}
	if err := broker.Decide("chat", pending.ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	err := <-done
	if !errors.Is(err, webaccess.ErrDenied) || !strings.Contains(err.Error(), "the user denied GET https://example.test/files/pack.zip (Web permission)") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("denied request: %v", err)
	}
	if note, blocked := waits.Report(); !blocked || !strings.Contains(note, "the user denied GET https://example.test/files/pack.zip") || strings.Contains(note, "secret") {
		t.Fatalf("denied request: %q %v", note, blocked)
	}

	ended, cancel := context.WithCancel(webaccess.WithPolicy(t.Context(), "ask", broker.Approver("ended")))
	go func() { done <- webaccess.Check(ended, webaccess.Request{URL: link}) }()
	waitForWebApproval(t, &broker, "ended")
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "waiting for the user's approval") {
		t.Fatalf("ended request: %v", err)
	}

	err = webaccess.Check(webaccess.WithPolicy(t.Context(), "none", nil), webaccess.Request{URL: link})
	if err == nil || !strings.Contains(err.Error(), "Web permission is None") || !strings.Contains(err.Error(), "example.test") {
		t.Fatalf("disabled web access: %v", err)
	}
	logs := readLogs()
	for _, want := range []string{"approval requested", "approval finished", "host:example.test", "decision:denied", "decision:ended", "waited_ms:"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs have no %q: %s", want, logs)
		}
	}
	if strings.Contains(logs, "token=") {
		t.Fatal("logs contain the link query")
	}
}

func TestShellReportsDeniedWebRequests(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("uses the curl.exe shipped with Windows")
	}
	setSolomonHome(t, t.TempDir())
	var broker webaccess.Broker
	ctx := webaccess.WithPolicy(t.Context(), "ask-new-links", broker.Approver("chat"))
	args, _ := json.Marshal(map[string]any{"command": "curl.exe -sS -o NUL https://example.test/pack; exit 0", "intent": "download", "timeoutSeconds": 20})
	type outcome struct {
		result any
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := tools.Exec(ctx, &tools.Env{ProjRoot: t.TempDir(), AllowDeferredTools: true, ParentToolName: "orchestrate"}, "agent", tooling.Invocation{Name: "shell", Args: args})
		done <- outcome{result, err}
	}()
	for len(broker.Pending("chat")) == 0 {
		select {
		case got := <-done:
			t.Fatalf("no approval was requested: %+v %v", got.result, got.err)
		default:
			runtime.Gosched()
		}
	}
	if err := broker.Decide("chat", broker.Pending("chat")[0].ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	if output, _ := got.result.(map[string]any)["output"].(string); !strings.Contains(output, "Solomon: Web permission: the user denied GET https://example.test/pack") {
		t.Fatalf("result = %+v", got.result)
	}
}

func TestMissingSignInNamesTheVaultProblem(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	for _, provider := range []*config.Provider{
		{Name: config.ProviderNameChatGPTSub, AuthKind: config.AuthKindOAuthChatGPT},
		{Name: config.ProviderNameClaudeSub, AuthKind: config.AuthKindOAuthClaude},
		{Name: config.ProviderNameCursorSub, AuthKind: config.AuthKindOAuthCursor},
	} {
		t.Run(provider.Name, func(t *testing.T) {
			for _, check := range []struct {
				problem error
				want    string
			}{
				{nil, "no sign-in is saved"},
				{errors.New("vault service not running"), "cannot read the vault, where your sign-in may be saved (vault service not running)"},
			} {
				config.SetVaultProblem(check.problem)
				t.Cleanup(func() { config.SetVaultProblem(nil) })
				_, err := config.ResolveProviderBearer(t.Context(), &config.Root{}, provider)
				if err == nil || !strings.HasPrefix(err.Error(), provider.Name+": ") || !strings.Contains(err.Error(), check.want) {
					t.Fatalf("error = %v, want %q", err, check.want)
				}
			}
		})
	}
}

func TestMissingAPIKeyNamesTheProvider(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	provider := &config.Provider{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"}
	if !config.MissingAPIKey(provider) {
		t.Fatal("a provider without a key looks usable")
	}
	_, err := config.ResolveProviderBearer(t.Context(), &config.Root{}, provider)
	if err == nil || !strings.Contains(err.Error(), "OpenRouter: missing API key: none is saved") {
		t.Fatalf("error = %v", err)
	}
	config.SetVaultProblem(errors.New("vault service not running"))
	t.Cleanup(func() { config.SetVaultProblem(nil) })
	_, err = config.ResolveProviderBearer(t.Context(), &config.Root{}, provider)
	if err == nil || !strings.Contains(err.Error(), "vault service not running") {
		t.Fatalf("error = %v", err)
	}
	if config.MissingAPIKey(&config.Provider{Name: config.ProviderNameClaudeSub, AuthKind: config.AuthKindOAuthClaude}) {
		t.Fatal("a subscription was treated as an API key provider")
	}
}

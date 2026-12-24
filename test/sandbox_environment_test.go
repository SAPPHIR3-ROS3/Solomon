package test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/isolation"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

func writeSandboxConfig(t *testing.T, home, content string) string {
	t.Helper()
	path := filepath.Join(home, "config.toml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSandboxEnvironmentPassesOnlyKnownAndChosenVariables(t *testing.T) {
	requireSandboxGit(t)
	home, private, root := t.TempDir(), t.TempDir(), t.TempDir()
	setSolomonHome(t, private)
	writeSandboxConfig(t, private, "[sandbox]\nenvironment = [\"CHOSEN_TOKEN\", \"SOLOMON_REPORTS_API_KEY\", \"PATH\"]\n")
	cargo := filepath.Join(home, ".cargo")
	if err := os.Mkdir(cargo, 0700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"HOME": home, "LANG": "it_IT.UTF-8", "TZ": "Europe/Rome", "CARGO_HOME": cargo, "JAVA_HOME": "/usr/lib", "XDG_DATA_DIRS": "/usr/share:" + cargo,
		"XDG_RUNTIME_DIR": "/run/user/1", "SSH_AUTH_SOCK": "/run/agent", "OTHER_TOKEN": "other-secret", "CHOSEN_TOKEN": "chosen-secret", "SOLOMON_REPORTS_API_KEY": "reports-secret",
	} {
		t.Setenv(name, value)
	}
	want := map[string]map[string]string{
		"workspace": {"CARGO_HOME": "", "XDG_DATA_DIRS": "/usr/share"},
		"user":      {"CARGO_HOME": cargo, "XDG_DATA_DIRS": "/usr/share:" + cargo},
	}
	for files, expected := range want {
		for name, value := range map[string]string{"LANG": "it_IT.UTF-8", "TZ": "Europe/Rome", "JAVA_HOME": "/usr/lib", "CHOSEN_TOKEN": "chosen-secret", "XDG_RUNTIME_DIR": "", "SSH_AUTH_SOCK": "", "OTHER_TOKEN": "", "SOLOMON_REPORTS_API_KEY": ""} {
			expected[name] = value
		}
		got := map[string]string{}
		for _, line := range strings.Split(sandboxShell(t, root, files, "env"), "\n") {
			name, value, _ := strings.Cut(line, "=")
			got[name] = value
		}
		for name, value := range expected {
			if got[name] != value {
				t.Errorf("%s: %s = %q, want %q", files, name, got[name], value)
			}
		}
	}
	ctx := usage.WithPolicy(context.Background(), usage.Policy{Level: "ask-execution", Root: root, Files: "workspace"})
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "echo $LANG $CHOSEN_TOKEN $PATH")
	cmd.Dir = root
	closeSandbox, err := isolation.Prepare(ctx, cmd, false, map[string]string{"LANG": "C", "PATH": "/usr/bin"})
	if err != nil {
		t.Fatal(err)
	}
	defer closeSandbox()
	if strings.Contains(strings.Join(cmd.Args, " "), "chosen-secret") {
		t.Fatal("variable values are visible in the process list")
	}
	if out, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "C chosen-secret /usr/bin" {
		t.Fatalf("explicit variables lost priority: %v %q", err, out)
	}
}

func TestSandboxVariableSettingIsReservedToTheInterface(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	path := writeSandboxConfig(t, os.Getenv("SOLOMON_HOME"), "user_name = \"Test\"\n")
	patch := func(origin, names string) (int, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"advanced": map[string]string{"sandbox.environment": names}})
		request, err := http.NewRequest(http.MethodPatch, server.URL+"/__solomon/gui-settings", strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(content)
	}
	for _, origin := range []string{"", "https://example.com"} {
		if status, body := patch(origin, "GH_TOKEN"); status != http.StatusForbidden {
			t.Fatalf("origin %q: %d %s", origin, status, body)
		}
	}
	for _, names := range []string{"PATH", "SOLOMON_REPORTS_API_KEY", "GIT_CONFIG_COUNT", "GH_TOKEN=secret", "A-B"} {
		if status, body := patch(server.URL, names); status != http.StatusBadRequest || strings.Contains(body, "=secret") {
			t.Fatalf("%q: %d %s", names, status, body)
		}
	}
	if status, body := patch(server.URL, "GH_TOKEN,  NPM_TOKEN, GH_TOKEN"); status != http.StatusOK || !strings.Contains(body, `"GH_TOKEN, NPM_TOKEN"`) {
		t.Fatalf("%d %s", status, body)
	}
	saved := guiConfigDocument(t, path)["sandbox"].(map[string]any)["environment"]
	if !reflect.DeepEqual(saved, []any{"GH_TOKEN", "NPM_TOKEN"}) || !reflect.DeepEqual(config.SandboxEnvironment(), []string{"GH_TOKEN", "NPM_TOKEN"}) {
		t.Fatalf("saved %v", saved)
	}
	if _, exposed := config.SettingsSpecs()["sandbox.environment"]; exposed {
		t.Fatal("agents can change the sandbox variables")
	}
	if status, body := patch(server.URL, ""); status != http.StatusOK || len(config.SandboxEnvironment()) != 0 {
		t.Fatalf("clear: %d %s", status, body)
	}
}

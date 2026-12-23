package test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

const mcpSecretsFile = `{
  // see below: comments are not JSON, this line is removed by the test
  "mcpServers": {
    "zeta": {
      "command": "run", "args": ["--port", "1"],
      "env": {"TOKEN" : "pa$$ \"q\" é", "FROM_ENV": "$HOME_TOKEN", "EMPTY": ""}
    },
    "my server": {"url": "https://example.com/mcp", "disabled": true,
      "headers": {"Authorization": "Bearer abc", "TOKEN": "h"}, "env": {"TOKEN": "e"},
      "oauth": {"clientId": "id", "clientSecret": "cs"}}
  },
  "other": {"mcpServers": {"x": {"env": {"A": "kept"}}}}
}
`

func writeMCP(t *testing.T, text string) string {
	t.Helper()
	setSolomonHome(t, t.TempDir())
	t.Setenv("SOLOMON_MCP_CONFIG", "")
	path := filepath.Join(os.Getenv("SOLOMON_HOME"), "mcp.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func mcpSecretsText() string {
	lines := strings.SplitAfter(mcpSecretsFile, "\n")
	return lines[0] + strings.Join(lines[2:], "")
}

func TestMCPSecretsMoveToVault(t *testing.T) {
	t.Setenv("HOME_TOKEN", "from-env")
	text := mcpSecretsText()
	path := writeMCP(t, text)
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	cfg, err := mcp.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := strings.TrimSuffix(config.MCPSecretKey("mcp", "my server", "x"), ".x")
	want := map[string]string{
		"mcp.zeta.TOKEN":                "pa$$ \"q\" é",
		server + ".Authorization":       "Bearer abc",
		server + ".TOKEN":               "e",
		server + ".header_TOKEN":        "h",
		server + ".oauth_client_secret": "cs",
	}
	if len(backend.secrets()) != len(want) {
		t.Fatalf("vault = %v", backend.entries)
	}
	expected := text
	for key, value := range want {
		if backend.entries[key] != value {
			t.Fatalf("%s = %q, want %q", key, backend.entries[key], value)
		}
	}
	// Only the values change; layout, order and other fields stay.
	for old, key := range map[string]string{
		`"pa$$ \"q\" é"`: "mcp.zeta.TOKEN", `"Bearer abc"`: server + ".Authorization", `"TOKEN": "h"`: "", `"TOKEN": "e"`: "", `"cs"`: server + ".oauth_client_secret",
	} {
		replacement := `"` + mcp.SecretReference(key) + `"`
		switch old {
		case `"TOKEN": "h"`:
			replacement = `"TOKEN": "` + mcp.SecretReference(server+".header_TOKEN") + `"`
		case `"TOKEN": "e"`:
			replacement = `"TOKEN": "` + mcp.SecretReference(server+".TOKEN") + `"`
		}
		expected = strings.Replace(expected, old, replacement, 1)
	}
	data, _ := os.ReadFile(path)
	if string(data) != expected {
		t.Fatalf("mcp.json:\n%s\nwant:\n%s", data, expected)
	}
	if len(cfg.Servers) != 1 || cfg.Servers[0].Env["TOKEN"] != mcp.SecretReference("mcp.zeta.TOKEN") || cfg.Servers[0].Env["FROM_ENV"] != "from-env" {
		t.Fatalf("config = %+v", cfg.Servers)
	}

	// Nothing left to move: no write, no vault change.
	applied := len(backend.applied)
	if _, err := mcp.LoadConfig(); err != nil || len(backend.applied) != applied {
		t.Fatalf("second load: %v, applied %d", err, len(backend.applied))
	}
	// A value written over the reference is the new secret.
	if err := os.WriteFile(path, []byte(strings.Replace(expected, mcp.SecretReference("mcp.zeta.TOKEN"), "rotated", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mcp.LoadConfig(); err != nil || backend.entries["mcp.zeta.TOKEN"] != "rotated" {
		t.Fatalf("rotated = %q, %v", backend.entries["mcp.zeta.TOKEN"], err)
	}
	if data, _ := os.ReadFile(path); string(data) != expected {
		t.Fatalf("after rotation:\n%s", data)
	}
}

func TestMCPSecretsStayInFileWithoutVault(t *testing.T) {
	text := `{"mcpServers":{"a":{"command":"x","env":{"K":"plain"}}}}`
	check := func(name, path string) {
		t.Helper()
		cfg, err := mcp.LoadConfig()
		if err != nil || cfg.Servers[0].Env["K"] != "plain" {
			t.Fatalf("%s: %+v, %v", name, cfg, err)
		}
		if data, _ := os.ReadFile(path); string(data) != text {
			t.Fatalf("%s rewrote mcp.json: %s", name, data)
		}
	}
	check("no backend", writeMCP(t, text))
	backend := &memorySecrets{entries: map[string]string{}, fail: errors.New("vault locked")}
	useSecrets(t, backend)
	path := writeMCP(t, text)
	check("locked vault", path)
	if len(backend.entries) != 0 {
		t.Fatalf("vault = %v", backend.entries)
	}
}

// tokenServer is an MCP server that only accepts "Bearer real".
func tokenServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "secret", Version: "1"}, nil)
	sdkmcp.AddTool(server, &sdkmcp.Tool{Name: "ping"}, func(context.Context, *sdkmcp.CallToolRequest, struct{}) (*sdkmcp.CallToolResult, any, error) {
		return &sdkmcp.CallToolResult{}, nil, nil
	})
	handler := sdkmcp.NewStreamableHTTPHandler(func(*http.Request) *sdkmcp.Server { return server }, nil)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer real" {
			http.Error(w, "denied", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(upstream.Close)
	return upstream
}

func connectedMCP(t *testing.T) []string {
	t.Helper()
	cfg, err := mcp.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	manager := mcp.NewManager(t.Context(), cfg, nil)
	defer manager.Close()
	var names []string
	for _, info := range manager.Servers() {
		if strings.Contains(info.URL, "real") {
			t.Fatalf("server info shows the secret: %s", info.URL)
		}
		names = append(names, info.Name)
	}
	return names
}

func TestMCPReferencesResolveOnConnect(t *testing.T) {
	upstream := tokenServer(t)
	header := func(value string) map[string]any {
		return map[string]any{"url": upstream.URL, "headers": map[string]string{"Authorization": value}}
	}
	data, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{
		"inside":   header("Bearer ${vault:mcp.a.T}"),
		"missing":  header("${vault:mcp.a.missing}"),
		"moved":    header("Bearer real"),
		"provider": header("Bearer ${vault:provider.x.api_key}"),
	}})
	writeMCP(t, string(data))
	useSecrets(t, &memorySecrets{entries: map[string]string{"mcp.a.T": "real", "provider.x.api_key": "real"}})
	// A missing value or a key that is not an MCP secret stops that server only.
	if got := strings.Join(connectedMCP(t), ","); got != "inside,moved" {
		t.Fatalf("connected = %q", got)
	}
}

func TestVaultFollowsMCPConfig(t *testing.T) {
	ref := func(key string) string { return `"` + mcp.SecretReference(key) + `"` }
	full := `{"mcpServers":{"a":{"command":"x","args":[` + ref("mcp.a.ARG") + `],"env":{"K":` + ref("mcp.a.K") + `}},"b":{"disabled":true,"command":"x","env":{"K":` + ref("mcp.b.K") + `}}}}`
	path := writeMCP(t, full)
	backend := &memorySecrets{entries: map[string]string{
		"mcp.a.ARG": "1", "mcp.a.K": "2", "mcp.b.K": "3", "mcp.gone.K": "4", "provider.x.api_key": "5",
	}}
	useSecrets(t, backend)
	step := func(name, text string, want ...string) {
		t.Helper()
		if text == "" {
			_ = os.Remove(path)
		} else if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = mcp.LoadConfig()
		if len(backend.secrets()) != len(want)+1 || backend.entries["provider.x.api_key"] != "5" {
			t.Fatalf("%s: vault = %v", name, backend.entries)
		}
		for _, key := range want {
			if _, ok := backend.entries[key]; !ok {
				t.Fatalf("%s: %s deleted", name, key)
			}
		}
	}
	step("unused key", full, "mcp.a.ARG", "mcp.a.K", "mcp.b.K")
	if mcp.SecretUser(backend.entries, "mcp.b.K") != path || mcp.SecretUser(backend.entries, "mcp.gone.K") != "" {
		t.Fatal("wrong use of secrets")
	}
	for _, broken := range []string{full[:40], "{}", `{"mcpServers":[]}`, " "} {
		step("unusable file "+broken, broken, "mcp.a.ARG", "mcp.a.K", "mcp.b.K")
	}
	step("variable removed", strings.Replace(full, `"env":{"K":`+ref("mcp.a.K")+`}`, `"env":{}`, 1), "mcp.a.ARG", "mcp.b.K")
	step("server removed and another added", `{"mcpServers":{"c":{"command":"x","env":{"K":"new"}},"b":{"command":"x","env":{"K":`+ref("mcp.b.K")+`}}}}`, "mcp.b.K", "mcp.c.K")
	step("file deleted", "")
}

// Sessions that load mcp.json at the same time never lose a secret.
func TestMCPSyncIsSafeInParallel(t *testing.T) {
	path := writeMCP(t, `{"mcpServers":{}}`)
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	for round := range 15 {
		name := fmt.Sprintf("K%d", round)
		if err := os.WriteFile(path, []byte(`{"mcpServers":{"a":{"command":"x","env":{"`+name+`":"value"}}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		var group sync.WaitGroup
		for range 6 {
			group.Go(func() { _, _ = mcp.LoadConfig() })
		}
		group.Wait()
		data, _ := os.ReadFile(path)
		if !strings.Contains(string(data), mcp.SecretReference("mcp.a."+name)) || len(backend.secrets()) != 1 || backend.entries["mcp.a."+name] != "value" {
			t.Fatalf("round %d: vault %v, file %s", round, backend.entries, data)
		}
	}
}

func TestVaultBelongsToTheStandardHome(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	t.Setenv("HOME", profile)
	for home, want := range map[string]bool{"": true, filepath.Join(profile, ".solomon"): true, filepath.Join(profile, "other"): false} {
		t.Setenv("SOLOMON_HOME", home)
		if paths.IsDefaultHome() != want {
			t.Fatalf("home %q: default = %v", home, !want)
		}
	}
}

// loadMCP writes text to path (unless empty), loads the configuration and
// returns the file with every reference resolved from the vault.
func loadMCP(t *testing.T, backend *memorySecrets, path, text string) (string, string) {
	t.Helper()
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := mcp.LoadConfig(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	resolved := string(data)
	for key, value := range backend.entries {
		resolved = strings.ReplaceAll(resolved, mcp.SecretReference(key), value)
	}
	return string(data), resolved
}

func vaultKeys(backend *memorySecrets) string {
	return strings.Join(slices.Sorted(maps.Keys(backend.secrets())), " ")
}

func TestMCPKeysFollowRenames(t *testing.T) {
	path := writeMCP(t, `{"mcpServers":{}}`)
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	rename := func(text string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(text) }
	step := func(name, text, resolved, keys string) string {
		t.Helper()
		data, got := loadMCP(t, backend, path, text)
		if got != resolved || vaultKeys(backend) != keys {
			t.Fatalf("%s:\n%s\nresolved %s\nwant     %s\nkeys %s, want %s", name, data, got, resolved, vaultKeys(backend), keys)
		}
		return data
	}

	plain := `{"mcpServers":{"a":{"command":"x","env":{"K":"1","L":"2"}},"b":{"command":"x","env":{"K":"3"}}}}`
	text := step("start", plain, plain, "mcp.a.K mcp.a.L mcp.b.K")
	want := rename(plain, `"a":`, `"new":`)
	text = step("server renamed", rename(text, `"a":`, `"new":`), want, "mcp.b.K mcp.new.K mcp.new.L")
	want = rename(want, `"L":`, `"M":`)
	text = step("variable renamed", rename(text, `"L":`, `"M":`), want, "mcp.b.K mcp.new.K mcp.new.M")
	want = rename(want, `"new":`, `"b":`, `"b":`, `"new":`)
	text = step("names swapped", rename(text, `"new":`, `"b":`, `"b":`, `"new":`), want, "mcp.b.K mcp.b.M mcp.new.K")
	if !strings.Contains(text, mcp.SecretReference("mcp.b.M")) {
		t.Fatalf("references not renamed: %s", text)
	}
	// The old name gets a new secret in the same edit.
	want = rename(want, `"M":"2"`, `"N":"2","M":"9"`)
	step("variable renamed and replaced", rename(text, `"M":"`+mcp.SecretReference("mcp.b.M")+`"`, `"N":"`+mcp.SecretReference("mcp.b.M")+`","M":"9"`), want, "mcp.b.K mcp.b.M mcp.b.N mcp.new.K")

	// References inside longer strings follow the server too; a reference to
	// the key of another existing server is shared on purpose.
	backend.entries = map[string]string{"mcp.old.T": "t", "mcp.s.K": "k"}
	ref := mcp.SecretReference
	text = step("inside strings and shared",
		`{"mcpServers":{"s":{"command":"x","env":{"K":"`+ref("mcp.s.K")+`"}},"u":{"command":"x","args":["--t=`+ref("mcp.old.T")+`"],"env":{"Z":"`+ref("mcp.s.K")+`"}}}}`,
		`{"mcpServers":{"s":{"command":"x","env":{"K":"k"}},"u":{"command":"x","args":["--t=t"],"env":{"Z":"k"}}}}`, "mcp.s.K mcp.u.T")
	if !strings.Contains(text, `"Z":"`+ref("mcp.s.K")) {
		t.Fatalf("shared reference changed: %s", text)
	}
}

func TestMCPFailedRewriteKeepsValues(t *testing.T) {
	ref := mcp.SecretReference
	text := `{"mcpServers":{"a":{"command":"x","env":{"K":"` + ref("mcp.b.K") + `"}},"b":{"command":"x","env":{"K":"` + ref("mcp.a.K") + `"}}}}`
	path := writeMCP(t, text)
	backend := &editingSecrets{memorySecrets: memorySecrets{entries: map[string]string{"mcp.a.K": "1", "mcp.b.K": "2"}}}
	// An editor saves the file between the vault change and the rewrite.
	saved := text + "\n"
	backend.during = func() { _ = os.WriteFile(path, []byte(saved), 0o600) }
	if err := mcp.AlignVault(t.Context(), backend, ""); err == nil {
		t.Fatal("a concurrent edit was overwritten silently")
	}
	data, _ := os.ReadFile(path)
	if string(data) != saved || backend.entries["mcp.a.K"] != "1" || backend.entries["mcp.b.K"] != "2" {
		t.Fatalf("file %s, vault %v", data, backend.entries)
	}
	if err := mcp.AlignVault(t.Context(), backend, ""); err != nil || backend.entries["mcp.a.K"] != "2" || backend.entries["mcp.b.K"] != "1" {
		t.Fatalf("retry: %v, vault %v", err, backend.entries)
	}
}

type editingSecrets struct {
	memorySecrets
	during func()
}

func (e *editingSecrets) Apply(ctx context.Context, changes map[string]string) error {
	if e.during != nil {
		e.during()
		e.during = nil
	}
	return e.memorySecrets.Apply(ctx, changes)
}

// Files chosen with SOLOMON_MCP_CONFIG are aligned like mcp.json and never
// share keys with it.
func TestMCPChosenFilesHaveTheirOwnKeys(t *testing.T) {
	plain := func(value string) string {
		return `{"mcpServers":{"a":{"command":"x","env":{"K":"` + value + `"}}}}`
	}
	standard := writeMCP(t, plain("standard"))
	backend := &memorySecrets{entries: map[string]string{}}
	useSecrets(t, backend)
	loadMCP(t, backend, standard, "")

	dir := t.TempDir()
	work, home := filepath.Join(dir, "work file.json"), filepath.Join(dir, "home.json")
	for path, value := range map[string]string{work: "work", home: "home"} {
		t.Setenv("SOLOMON_MCP_CONFIG", path)
		if data, resolved := loadMCP(t, backend, path, plain(value)); resolved != plain(value) || strings.Contains(data, `"`+value+`"`) {
			t.Fatalf("%s: %s", path, data)
		}
	}
	count := func(prefix string) int {
		total := 0
		for key := range backend.secrets() {
			if strings.HasPrefix(key, prefix) {
				total++
			}
		}
		return total
	}
	// One secret each, plus the path of the two chosen files.
	if len(backend.secrets()) != 5 || count("mcp.a.K") != 1 || count("mcp-work_file-") != 2 || count("mcp-home-") != 2 {
		t.Fatalf("vault = %s", vaultKeys(backend))
	}

	// A moved file keeps its secrets under its new name.
	moved := filepath.Join(dir, "moved.json")
	if err := os.Rename(work, moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SOLOMON_MCP_CONFIG", moved)
	if _, resolved := loadMCP(t, backend, moved, ""); resolved != plain("work") || count("mcp-moved-") != 2 || count("mcp-work_file-") != 0 {
		t.Fatalf("moved: %s, vault %s", resolved, vaultKeys(backend))
	}

	// Sessions on the standard file notice changes to the others: a deleted
	// file loses its keys, one that cannot be reached keeps them.
	t.Setenv("SOLOMON_MCP_CONFIG", "")
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	loadMCP(t, backend, standard, "")
	if count("mcp-moved-") != 0 || count("mcp-home-") != 2 || count("mcp.a.K") != 1 {
		t.Fatalf("deleted: vault %s", vaultKeys(backend))
	}
	if err := os.Rename(dir, dir+"-away"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir + "-away") })
	loadMCP(t, backend, standard, "")
	if count("mcp-home-") != 2 {
		t.Fatalf("unreachable: vault %s", vaultKeys(backend))
	}
}

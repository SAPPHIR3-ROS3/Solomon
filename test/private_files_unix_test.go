//go:build !windows

package test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
)

func TestConfigurationFilesOpenToOthersAreClosed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SOLOMON_HOME", home)
	shared := filepath.Join(t.TempDir(), "shared.json")
	files := map[string]string{filepath.Join(home, "config.toml"): "server_port = 64001\n", filepath.Join(home, "mcp.json"): `{"mcpServers":{}}`, shared: `{"mcpServers":{}}`}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func() {
		t.Helper()
		if _, err := config.Load(); err != nil {
			t.Fatal(err)
		}
		if _, err := mcp.LoadConfig(); err != nil {
			t.Fatal(err)
		}
	}
	load()
	t.Setenv("SOLOMON_MCP_CONFIG", shared)
	load()
	for path := range files {
		want := os.FileMode(0o600)
		if path == shared {
			want = 0o644
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v, want %v", filepath.Base(path), info.Mode().Perm(), err, want)
		}
	}
}

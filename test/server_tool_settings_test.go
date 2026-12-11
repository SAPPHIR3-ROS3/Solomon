package test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSettingsDaemonStartupPreferences(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	startup := config.EmptyRoot()
	if err := config.Save(startup); err != nil {
		t.Fatal(err)
	}
	env := &tools.Env{
		ActiveServerSettings: func() map[string]any {
			return map[string]any{"server_port": config.DefaultServerPort}
		},
		ReloadSettings: func(context.Context, *config.Root) error {
			t.Fatal("startup preferences must not trigger live reload")
			return nil
		},
	}
	call := func(action string, fields map[string]any) (map[string]any, error) {
		fields["action"], fields["intent"] = action, "Configure the daemon"
		args, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		result, err := tools.Exec(context.Background(), env, "agent", tooling.Invocation{Name: "settings", Args: args})
		if err != nil {
			return nil, err
		}
		return result.(map[string]any), nil
	}
	update := func(key string, value, expected any) (map[string]any, error) {
		return call("update", map[string]any{"key": key, "value": value, "expected": expected})
	}
	if _, err := update("server.dev_mode", true, nil); err == nil {
		t.Fatal("enabled development mode without a source directory")
	}
	if _, err := update("server_port", 65536, config.DefaultServerPort); err == nil {
		t.Fatal("accepted an invalid port")
	}
	result, err := update("server_port", 64120, config.DefaultServerPort)
	if err != nil || result["restart_required"] != true || result["applied"] != false {
		t.Fatalf("unexpected port update: %v, %v", result, err)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "src"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := update("server.dev_directory", dir, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := update("server.dev_mode", true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := update("server.dev_directory", "", dir); err == nil {
		t.Fatal("removed the source directory while development mode was enabled")
	}
	read, err := call("read", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	values := read["values"].(map[string]any)
	if values["server_port"] != 64120 || values["server.dev_mode"] != true || values["server.dev_directory"] != dir {
		t.Fatalf("unexpected persisted settings: %v", values)
	}
	if active := read["active_server"].(map[string]any); active["server_port"] != config.DefaultServerPort {
		t.Fatalf("unexpected active server settings: %v", active)
	}
}

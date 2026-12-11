package test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSettingsGUIChatPreferences(t *testing.T) {
	setSolomonHome(t, t.TempDir())
	root := config.EmptyRoot()
	if err := config.Save(root); err != nil {
		t.Fatal(err)
	}
	call := func(args string) (any, error) {
		return tools.Exec(context.Background(), &tools.Env{}, "agent", tooling.Invocation{Name: "settings", Args: json.RawMessage(args)})
	}
	result, err := call(`{"action":"update","key":"gui.chat.floating_letters_density","value":"high","expected":null,"intent":"Change display density"}`)
	if err != nil {
		t.Fatal(err)
	}
	if response := result.(map[string]any); response["persisted"] != true || response["restart_required"] != false {
		t.Fatalf("unexpected update response: %v", response)
	}
	gui, err := config.ReadGUISettings()
	if err != nil {
		t.Fatal(err)
	}
	if gui.Chat.FloatingLettersDensity == nil || *gui.Chat.FloatingLettersDensity != "high" {
		t.Fatalf("unexpected GUI preferences: %+v", gui.Chat)
	}
	enabled := true
	if _, err := config.UpdateGUIChatSettings(config.GUIChatSettings{FloatingLetters: &enabled}); err != nil {
		t.Fatal(err)
	}
	result, err = call(`{"action":"read","intent":"Read GUI preferences"}`)
	if err != nil {
		t.Fatal(err)
	}
	values := result.(map[string]any)["values"].(map[string]any)
	if values["gui.chat.floating_letters"] != true || values["gui.chat.floating_letters_density"] != "high" {
		t.Fatalf("unexpected saved preferences: %v", values)
	}
	for _, args := range []string{
		`{"action":"update","key":"gui.chat.floating_letters_density","value":"invalid","expected":"high","intent":"Validate display density"}`,
		`{"action":"update","key":"gui.chat.floating_letters","value":false,"expected":null,"intent":"Reject a stale update"}`,
	} {
		if _, err := call(args); err == nil {
			t.Fatalf("accepted invalid or stale update: %s", args)
		}
	}
}

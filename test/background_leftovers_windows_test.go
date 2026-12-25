package test

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

const containerMappings = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppContainer\Mappings`

func sandboxProfiles(t *testing.T) []string {
	t.Helper()
	root, err := registry.OpenKey(registry.CURRENT_USER, containerMappings, registry.READ)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func TestBackgroundShellLeavesNothingBehind(t *testing.T) {
	for _, place := range shellPlaces("") {
		t.Run(place.name, func(t *testing.T) {
			rt := newTurnLoopRuntime(t, &turnScriptBackend{}, nil, nil)
			place.policy.Root = rt.ProjRoot
			temp, err := os.MkdirTemp("", "bg-*")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(temp) })
			t.Setenv("TEMP", temp)
			t.Setenv("TMP", temp)
			before := sandboxProfiles(t)
			port := freePort(t)
			id := startServer(t, rt, place, port, httpServer(t, port, "127.0.0.1"))
			if _, err := shellCall(place.context(t.Context()), t, rt, map[string]any{"command": "echo ok", "trueshell": place.host}); err != nil {
				t.Fatal(err)
			}
			if _, err := callRuntimeTool(t, rt, "activeRuns", map[string]any{"action": "stop", "runId": id}); err != nil {
				t.Fatal(err)
			}
			// Other test processes create profiles too, and remove them later.
			left := slices.DeleteFunc(sandboxProfiles(t), func(name string) bool { return slices.Contains(before, name) })
			for deadline := time.Now().Add(time.Minute); len(left) > 0 && time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
				current := sandboxProfiles(t)
				left = slices.DeleteFunc(left, func(name string) bool { return !slices.Contains(current, name) })
			}
			if len(left) > 0 {
				t.Errorf("AppContainer profiles left behind: %v", left)
			}
			entries, err := os.ReadDir(temp)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if !strings.HasSuffix(entry.Name(), ".lock") && !strings.HasPrefix(entry.Name(), "solomon-changes-") {
					t.Errorf("%s was left in the temporary directory", entry.Name())
				}
			}
		})
	}
}

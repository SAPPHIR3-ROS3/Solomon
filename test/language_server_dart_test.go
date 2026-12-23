package test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/session"
)

func TestLanguageServerLiveDart(t *testing.T) {
	liveLanguageServer(t, "dart")
	root := writeProject(t, map[string]string{
		"pubspec.yaml":    "name: fixture\nenvironment:\n  sdk: ^3.0.0\n",
		"lib/greet.dart":  "String greet(String name) => 'Hello $name';\n",
		"lib/main.dart":   "import 'dart:io';\nimport 'greet.dart';\n\nvoid main() {\n  greet('a');\n  greet('b');\n}\n",
		"lib/broken.dart": "int value = 'text';\n",
	})
	env := &agenttools.Env{ProjRoot: root}
	references := mustQueryLanguage(t, env, map[string]any{"action": "references", "path": "lib/greet.dart", "symbol": "greet"})
	if got := strings.Join(locations(references.Items), " "); !strings.Contains(got, "lib/main.dart:5 lib/main.dart:6") {
		t.Fatalf("references: %+v", references)
	}
	diagnostics := mustQueryLanguage(t, env, map[string]any{"action": "diagnostics", "path": "lib"})
	if !slices.ContainsFunc(diagnostics.Items, func(item session.Item) bool { return item.Path == "lib/broken.dart" && item.Severity == "error" }) {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if organized := mustQueryLanguage(t, env, map[string]any{"action": "codeAction", "path": "lib/main.dart", "kind": "source.organizeImports", "apply": true}); !organized.Applied {
		t.Fatalf("organize imports: %+v", organized)
	}
	if text, _ := os.ReadFile(filepath.Join(root, "lib", "main.dart")); strings.Contains(string(text), "dart:io") {
		t.Fatalf("organized source: %s", text)
	}
	if renamed := mustQueryLanguage(t, env, map[string]any{"action": "rename", "path": "lib/greet.dart", "symbol": "greet", "newName": "welcome", "apply": true}); !renamed.Applied || len(renamed.Files) != 2 {
		t.Fatalf("rename: %+v", renamed)
	}
}

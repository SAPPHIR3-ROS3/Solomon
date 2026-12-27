package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseWorkflowAcceptsOnlyNewCalendarTags(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "release", "version.sh"))
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, tc := range []struct{ tag, want string }{
		{"", "v2026.1024.4"}, {"v2026.1024.5", "v2026.1024.5"},
		{"v2026.1024.3", ""}, {"v2026.1023.5", ""}, {"v2026.1024.04", ""},
		{"v2026.1024.5; echo injected", ""}, {"v2026.1024.5-dev", ""},
		{"withdrawn", "v2026.1024.6"}, {"withdrawn v2026.1024.5", ""}, {"withdrawn v2026.1024.6", "v2026.1024.6"},
	} {
		t.Run("requested="+tc.tag, func(t *testing.T) {
			output, environment := filepath.Join(t.TempDir(), "output"), filepath.Join(t.TempDir(), "env")
			fixture := `
git() {
 case "$*" in
  'fetch --tags origin') return 0 ;;
  'tag -l '*) printf '%s\n' v2026.1024.0 v2026.1024.3 v2026.1024.not-a-revision ;;
  'ls-remote origin refs/withdrawn/v2026.1024.*') printf '%b' "$WITHDRAWN" ;;
  *) return 97 ;;
 esac
}
date() {
 case "$*" in '-u +%Y') echo 2026 ;; '-u +%m') echo 10 ;; '-u +%d') echo 24 ;; *) return 98 ;; esac
}
` + script
			requested, withdrawn := strings.CutPrefix(tc.tag, "withdrawn")
			refs := ""
			if withdrawn {
				refs = `abc\trefs/withdrawn/v2026.1024.5\n`
			}
			command := exec.Command(installerBash(t), "-c", fixture)
			command.Env = append(os.Environ(), "REQUESTED_RELEASE_TAG="+strings.TrimSpace(requested), "WITHDRAWN="+refs, "NIGHTLY_TAG=", "GITHUB_OUTPUT="+filepath.ToSlash(output), "GITHUB_ENV="+filepath.ToSlash(environment))
			logs, err := command.CombinedOutput()
			if tc.want == "" {
				if err == nil {
					t.Fatalf("accepted invalid tag: %s", logs)
				}
				return
			}
			if err != nil {
				t.Fatalf("version selection: %v\n%s", err, logs)
			}
			selected, err := os.ReadFile(output)
			if err != nil || strings.TrimSpace(string(selected)) != "ver="+tc.want {
				t.Fatalf("version=%s, %v", selected, err)
			}
			if exported, err := os.ReadFile(environment); err != nil || strings.TrimSpace(string(exported)) != "VER="+tc.want {
				t.Fatalf("later steps get %s, %v", exported, err)
			}
		})
	}
}

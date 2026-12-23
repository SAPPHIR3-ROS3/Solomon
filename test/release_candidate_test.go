package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// runReleaseScript runs a release script with gh replaced by the shell function
// body fake, in dir. It returns the output and the gh calls.
func runReleaseScript(t *testing.T, script, fake, dir string, env ...string) (string, string, error) {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "calls")
	content := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"$CALL_LOG\"\n" + fake
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := `export PATH="$(cd "$1" && pwd):$PATH"; exec bash "$2"`
	command := exec.Command(installerBash(t), "-c", fixture, "release-test", filepath.ToSlash(bin), filepath.ToSlash(filepath.Join(repoRoot(t), script)))
	command.Dir = dir
	command.Env = append(os.Environ(), append([]string{"CALL_LOG=" + filepath.ToSlash(log), "GITHUB_REPOSITORY=owner/repo"}, env...)...)
	output, err := command.CombinedOutput()
	calls, _ := os.ReadFile(log)
	return string(output), string(calls), err
}

func TestHelperReleaseWaitsForTheTestSuite(t *testing.T) {
	for state, passes := range map[string]bool{
		"completed success": true, "completed failure": false, "completed cancelled": false, "in_progress ": false, "null null": false,
	} {
		output, calls, err := runReleaseScript(t, "scripts/release/helper/wait_tests.sh", "echo '"+state+"'\n", t.TempDir(),
			"GITHUB_SHA=abc", "WAIT_ATTEMPTS=2", "WAIT_SECONDS=0")
		if (err == nil) != passes || !strings.Contains(calls, "--commit abc") {
			t.Errorf("%q: %v %s", state, err, output)
		}
	}
}

func TestHelperReleasePublishesOnlyTheTriedCandidate(t *testing.T) {
	const fake = `case "$*" in
 "run list"*) echo "${RUNNING:-0}" ;;
 "release view"*) echo "${LATEST:-v2026.1.0}" ;;
 "release download"*) while [[ $# -gt 0 ]]; do [[ "$1" == --dir ]] && printf '%s' "${PUBLISHED:-old}" > "$2/checksums.txt"; shift; done ;;
esac
`
	for _, tc := range []struct{ name, env, asset string }{
		{"unchanged", "", "helper"},
		{"full release running", "RUNNING=1", "helper"},
		{"newer release", "LATEST=v2026.2.0", "helper"},
		{"manifest changed", "PUBLISHED=new", "helper"},
		{"asset changed", "", "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for path, data := range map[string]string{
				"backup/checksums.txt":   "old",
				"dist/checksums.txt":     "b4c5ef7dd4ea1d3e8be5b0a4d5a1c3df0f5b3b8bd0c5a1a2f1d3c4b5a6978877  solomonh-v2026.1.0-linux-amd64\n",
				"dist/checksums.txt.sig": "signature", "dist/solomonh-v2026.1.0-r2-linux-amd64": "helper",
			} {
				if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			list := exec.Command(installerBash(t), "-c", "cd dist && sha256sum solomonh-v2026.1.0-r2-linux-amd64 >> checksums.txt")
			list.Dir = dir
			if output, err := list.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, output)
			}
			if err := os.WriteFile(filepath.Join(dir, "dist/solomonh-v2026.1.0-r2-linux-amd64"), []byte(tc.asset), 0o600); err != nil {
				t.Fatal(err)
			}
			started := filepath.Join(dir, "output")
			output, calls, err := runReleaseScript(t, "scripts/release/helper/upload.sh", fake, dir,
				"TAG=v2026.1.0", "REVISION=2", "GITHUB_OUTPUT="+filepath.ToSlash(started), tc.env)
			published := strings.Contains(calls, "release upload")
			_, startedErr := os.Stat(started)
			if tc.name == "unchanged" {
				if err != nil || startedErr != nil || strings.Index(calls, "dist/solomonh-") > strings.Index(calls, "dist/checksums.txt.sig") {
					t.Fatalf("not published: %v %s\n%s", err, output, calls)
				}
				return
			}
			// Without the started mark the rollback leaves the manifest alone.
			if err == nil || published || startedErr == nil {
				t.Fatalf("published: %v %s\n%s", err, output, calls)
			}
		})
	}
}

func TestReleasePromotionRequiresThePreviousLatest(t *testing.T) {
	const fake = `case "$*" in
 *releases/latest*) if [[ -e promoted ]]; then echo v2026.2.0; else echo "$LATEST"; fi ;;
 "release edit"*) touch promoted ;;
esac
`
	for latest, promotes := range map[string]bool{"v2026.1.0": true, "v2026.1.1": false} {
		output, calls, err := runReleaseScript(t, "scripts/release/promote.sh", fake, t.TempDir(),
			"RELEASE_TAG=v2026.2.0", "PREVIOUS_TAG=v2026.1.0", "LATEST="+latest)
		if (err == nil) != promotes || strings.Contains(calls, "release edit v2026.2.0 --repo owner/repo --prerelease=false --latest") != promotes {
			t.Errorf("latest %s: %v %s\n%s", latest, err, output, calls)
		}
	}
}

// Clients must never see binaries that were not tried on every platform.
func TestReleaseWorkflowsTryBeforePublishing(t *testing.T) {
	type job struct {
		Needs    any    `yaml:"needs"`
		If       string `yaml:"if"`
		Strategy struct {
			Matrix struct {
				OS []string `yaml:"os"`
			} `yaml:"matrix"`
		} `yaml:"strategy"`
	}
	load := func(path string) (map[string]job, string) {
		data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows", path))
		if err != nil {
			t.Fatal(err)
		}
		var workflow struct {
			Jobs map[string]job `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(data, &workflow); err != nil {
			t.Fatal(err)
		}
		return workflow.Jobs, string(data)
	}
	needs := func(j job, name string) bool {
		if list, ok := j.Needs.([]any); ok {
			return slices.Contains(list, any(name))
		}
		return j.Needs == name
	}
	helper, text := load("helper-release.yml")
	for _, name := range []string{"candidate", "smoke", "tests"} {
		if !needs(helper["publish"], name) {
			t.Errorf("the helper is published without %s", name)
		}
	}
	if helper["publish"].If != "" || len(helper["smoke"].Strategy.Matrix.OS) != 3 || !strings.Contains(text, "- internal/vault/**") {
		t.Error("the helper candidate is not tried on every platform")
	}
	release, _ := load("release.yml")
	if !needs(release["promote"], "candidate_smoke") || !strings.Contains(release["promote"].If, "needs.candidate_smoke.result == 'success'") ||
		len(release["candidate_smoke"].Strategy.Matrix.OS) != 3 || !needs(release["post_release_smoke"], "promote") {
		t.Error("the release is promoted before it was tried")
	}
	for _, name := range []string{"candidate_smoke", "promote", "post_release_smoke"} {
		if !needs(release["rollback"], name) {
			t.Errorf("a failed %s is not rolled back", name)
		}
	}
	publish, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts/release/publish.sh"))
	if err != nil || !strings.Contains(string(publish), "--prerelease --latest=false") {
		t.Errorf("the release is latest before it was tried: %v", err)
	}
}

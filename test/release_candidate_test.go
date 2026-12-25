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

func TestHelperReleasePlan(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		command.Dir = dir
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	repo := t.TempDir()
	commit := func(path string) string {
		t.Helper()
		file := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(t.Name()+path), 0o600); err != nil {
			t.Fatal(err)
		}
		git(repo, "add", ".")
		git(repo, "commit", "-m", path)
		return git(repo, "rev-parse", "HEAD")
	}
	git(repo, "init")
	commit("cmd/solomonh/main.go")
	git(repo, "tag", "v2026.1.0")
	other := commit("README.md")
	vaultChange := commit("internal/vault/vault.go")
	last := commit("docs/x.md")
	trustChange := commit("internal/updater/build_version.go")
	updaterChange := commit("internal/updater/check.go")
	const fake = `jobs() { jq -n "{$1} | {jobs: to_entries | map({name: .key, conclusion: .value})}"; }
case "$*" in
 "run list"*workflow_dispatch*) echo "${RUNNING:-0}" ;;
 "run list"*) echo "9 current"; echo "8 unfinished"; echo "7 helperfailed"; [[ -z "$BASE" ]] || echo "6 $BASE" ;;
 *runs/8/*) jobs '"test (a)":null,"helper_rollback":null' ;;
 *runs/7/*) jobs '"test (a)":"success","helper_published":"failure","helper_rollback":"success"' ;;
 *runs/6/*) jobs '"test (a)":"success","helper_plan":"success","helper_rollback":"skipped","release":"failure","nightly_finish":null' ;;
 api*) exit 1 ;;
 "release view"*tagName*) echo v2026.1.0 ;;
 "release view"*) echo "$ASSETS" ;;
esac
`
	const r2 = "solomonh-v2026.1.0-r2-linux-amd64"
	for _, tc := range []struct{ name, event, head, base, assets, want string }{
		{"unchanged since the last good push", "push", last, vaultChange, r2, "revision=3 skip=true"},
		{"changed in an earlier failed push", "push", last, other, r2, "revision=3 skip=false"},
		{"trusted releases changed", "push", updaterChange, last, r2, "revision=3 skip=false"},
		{"rest of the updater changed", "push", updaterChange, trustChange, r2, "revision=3 skip=true"},
		{"no good push known", "push", last, "", r2, "revision=3 skip=false"},
		{"same as the release", "push", other, "", "", "revision=2 skip=true"},
		{"requested", "workflow_dispatch", last, last, r2, "revision=3 skip=false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			git(repo, "checkout", "-q", tc.head)
			path := filepath.Join(t.TempDir(), "output")
			output, _, err := runReleaseScript(t, "scripts/release/helper/plan.sh", fake, repo,
				"EVENT_NAME="+tc.event, "GITHUB_RUN_ID=9", "BASE="+tc.base, "ASSETS="+tc.assets, "GITHUB_OUTPUT="+filepath.ToSlash(path))
			if err != nil {
				t.Fatalf("%v %s", err, output)
			}
			got, err := os.ReadFile(path)
			if err != nil || strings.Join(strings.Fields(string(got)), " ") != "tag=v2026.1.0 "+tc.want {
				t.Fatalf("plan %q, want %s: %v", got, tc.want, err)
			}
		})
	}
}

func TestHelperReleasePublishesOnlyTheTriedCandidate(t *testing.T) {
	const fake = `case "$*" in
 "run list"*) echo "${RUNNING:-0}" ;;
 api*commits/main*) echo "${NEWEST:-abc}" ;;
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
		{"newer push", "NEWEST=def", "helper"},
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
			list := exec.Command(installerBash(t), "-c", "cd dist && { sha256sum solomonh-v2026.1.0-r2-linux-amd64 2>/dev/null || shasum -a 256 solomonh-v2026.1.0-r2-linux-amd64; } >> checksums.txt")
			list.Dir = dir
			if output, err := list.CombinedOutput(); err != nil {
				t.Fatalf("%v %s", err, output)
			}
			if err := os.WriteFile(filepath.Join(dir, "dist/solomonh-v2026.1.0-r2-linux-amd64"), []byte(tc.asset), 0o600); err != nil {
				t.Fatal(err)
			}
			started := filepath.Join(dir, "output")
			output, calls, err := runReleaseScript(t, "scripts/release/helper/upload.sh", fake, dir,
				"TAG=v2026.1.0", "REVISION=2", "GITHUB_EVENT_NAME=push", "GITHUB_SHA=abc", "GITHUB_OUTPUT="+filepath.ToSlash(started), tc.env)
			published := strings.Contains(calls, "release upload")
			_, startedErr := os.Stat(started)
			if tc.name == "unchanged" {
				if err != nil || startedErr != nil || strings.Index(calls, "dist/solomonh-") > strings.Index(calls, "dist/checksums.txt.sig") {
					t.Fatalf("not published: %v %s\n%s", err, output, calls)
				}
				return
			}
			// Without the started mark the rollback leaves the manifest alone.
			// A newer push publishes the helper itself: that is not an error.
			if (err == nil) != (tc.name == "newer push") || published || startedErr == nil {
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
	load := func(path string) map[string]job {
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
		return workflow.Jobs
	}
	needs := func(j job, name string) bool {
		if list, ok := j.Needs.([]any); ok {
			return slices.Contains(list, any(name))
		}
		return j.Needs == name
	}
	// One release process: every step is a job of the same workflow.
	workflows, err := filepath.Glob(filepath.Join(repoRoot(t), ".github/workflows/*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range workflows {
		if data, err := os.ReadFile(path); err != nil || (filepath.Base(path) != "release.yml" && strings.Contains(string(data), "scripts/release/")) {
			t.Errorf("%s releases outside release.yml: %v", filepath.Base(path), err)
		}
	}
	release := load("release.yml")
	for _, name := range []string{"helper_candidate", "helper_smoke", "test"} {
		if !needs(release["helper_publish"], name) {
			t.Errorf("the helper is published without %s", name)
		}
	}
	publishIf := release["helper_publish"].If
	if !strings.Contains(publishIf, "needs.helper_smoke.result == 'success' &&") || !strings.Contains(publishIf, "needs.test.result == 'success'") ||
		len(release["helper_smoke"].Strategy.Matrix.OS) != 3 {
		t.Error("the helper is published before it was tried on every platform")
	}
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

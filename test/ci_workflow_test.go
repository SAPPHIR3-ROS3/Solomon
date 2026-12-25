package test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func ciTestJobs(t *testing.T) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Name     string
			Strategy struct {
				Matrix struct {
					Include []struct{ OS, Part string }
				}
			}
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	job := workflow.Jobs["test"]
	if job.Name != "test (${{ matrix.os }}, ${{ matrix.part }})" {
		t.Fatalf("check_prior_ci_tests.sh does not know the job name %q", job.Name)
	}
	parts := map[string][]string{}
	for _, entry := range job.Strategy.Matrix.Include {
		parts[entry.OS] = append(parts[entry.OS], entry.Part)
	}
	return parts
}

func TestCIRunsEveryPartOfTheSuite(t *testing.T) {
	jobs := ciTestJobs(t)
	for _, system := range []string{"ubuntu-latest", "windows-latest", "macos-latest"} {
		want := []string{"checks"}
		for i := 1; i < len(jobs[system]); i++ {
			want = append(want, fmt.Sprintf("%d/%d", i, len(jobs[system])-1))
		}
		if len(want) < 2 || !slices.Equal(jobs[system], want) {
			t.Errorf("%s runs %v, want %v", system, jobs[system], want)
		}
	}
}

func TestReleaseReusesOnlyACompleteCIRun(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the release checks run on Ubuntu")
	}
	var names []string
	for system, parts := range ciTestJobs(t) {
		for _, part := range parts {
			names = append(names, fmt.Sprintf("test (%s, %s)", system, part))
		}
	}
	run := func(successful []string) string {
		path := filepath.Join(t.TempDir(), "output")
		output, _, err := runReleaseScript(t, "scripts/check_prior_ci_tests.sh", "printf '%s\\n' \"$NAMES\"\n", t.TempDir(),
			"GITHUB_SHA=abc", "GITHUB_OUTPUT="+path, "NAMES="+strings.Join(successful, "\n"))
		if err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	if got := run(append([]string{"helper_plan"}, names...)); got != "skip_tests=true" {
		t.Fatalf("complete run: %s", got)
	}
	for i, name := range names {
		if got := run(slices.Delete(slices.Clone(names), i, i+1)); got != "skip_tests=false" {
			t.Errorf("without %s: %s", name, got)
		}
	}
}

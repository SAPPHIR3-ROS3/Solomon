package test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"
)

type nightlyRemote struct {
	t      *testing.T
	remote string
}

func nightlyGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func newNightlyRemote(t *testing.T) (nightlyRemote, []string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("nightly scripts run on Ubuntu")
	}
	remote, work := t.TempDir(), t.TempDir()
	nightlyGit(t, remote, "init", "--bare", "-b", "main")
	nightlyGit(t, work, "init", "-b", "main")
	var commits []string
	for range 3 {
		nightlyGit(t, work, "commit", "--allow-empty", "-m", "change")
		commits = append(commits, nightlyGit(t, work, "rev-parse", "HEAD"))
	}
	nightlyGit(t, work, "push", remote, "main")
	return nightlyRemote{t, remote}, commits
}

// checkout is the shallow clone that Actions makes of the pushed commit.
func (r nightlyRemote) checkout(commit string) string {
	r.t.Helper()
	dir := r.t.TempDir()
	nightlyGit(r.t, dir, "init", "-b", "main")
	nightlyGit(r.t, dir, "remote", "add", "origin", "file://"+r.remote)
	nightlyGit(r.t, dir, "fetch", "--depth=1", "origin", commit)
	nightlyGit(r.t, dir, "checkout", "--detach", "FETCH_HEAD")
	return dir
}

func (r nightlyRemote) plan(dir, passed string) string {
	path := filepath.Join(r.t.TempDir(), "output")
	command := exec.Command("bash", filepath.Join(repoRoot(r.t), "scripts/release/nightly/plan.sh"))
	command.Dir = dir
	command.Env = append(os.Environ(), "DEFAULT_BRANCH=main", "PASSED_AT="+passed, "GITHUB_OUTPUT="+path)
	if output, err := command.CombinedOutput(); err != nil {
		r.t.Errorf("plan: %v\n%s", err, output)
	}
	data, _ := os.ReadFile(path)
	return strings.TrimPrefix(strings.TrimSpace(string(data)), "ver=")
}

func (r nightlyRemote) finish(dir, ver, result string) string {
	r.t.Helper()
	output, calls, err := runReleaseScript(r.t, "scripts/release/nightly/finish.sh", "", dir, "VER="+ver, "RESULT="+result)
	if err != nil {
		r.t.Fatalf("finish: %v\n%s", err, output)
	}
	return calls
}

// tag publishes the commit with the embedded assets on top of the source.
func (r nightlyRemote) tag(dir, ver string) {
	r.t.Helper()
	nightlyGit(r.t, dir, "commit", "--allow-empty", "-m", "assets")
	nightlyGit(r.t, dir, "tag", "-a", ver, "-m", ver)
	nightlyGit(r.t, dir, "push", "origin", "refs/tags/"+ver)
	nightlyGit(r.t, dir, "checkout", "--detach", "HEAD^")
}

func (r nightlyRemote) refs() string {
	r.t.Helper()
	return nightlyGit(r.t, r.remote, "for-each-ref", "--format=%(refname)", "refs/tags", "refs/nightly")
}

func TestNightlyIsTheFirstCommitThatPasses(t *testing.T) {
	remote, commits := newNightlyRemote(t)
	const day = "2026-12-25T10:00:00Z"
	late := remote.checkout(commits[1])
	if got := remote.plan(late, day); got != "nightly-2026-12-25" {
		t.Fatalf("first to pass: %q", got)
	}
	for _, other := range []string{commits[0], commits[2]} {
		if got := remote.plan(remote.checkout(other), day); got != "" {
			t.Fatalf("%s took the day of a commit that passed earlier: %q", other, got)
		}
	}
	if got := remote.plan(late, day); got != "nightly-2026-12-25" {
		t.Fatalf("restarted plan: %q", got)
	}
	remote.tag(late, "nightly-2026-12-25")
	remote.finish(late, "nightly-2026-12-25", "success")
	if refs := remote.refs(); refs != "refs/tags/nightly-2026-12-25" {
		t.Fatalf("after publishing: %s", refs)
	}
	newest := remote.checkout(commits[2])
	if got := remote.plan(newest, "2026-12-25T22:59:59Z"); got != "" {
		t.Fatalf("second nightly of the day: %q", got)
	}
	if got := remote.plan(newest, "2026-12-25T23:00:00Z"); got != "nightly-2026-12-26" {
		t.Fatalf("passed after midnight in Rome: %q", got)
	}
}

func TestNightlyClaimHasOneWinner(t *testing.T) {
	remote, commits := newNightlyRemote(t)
	won := make([]string, len(commits))
	var group sync.WaitGroup
	for i, commit := range commits {
		dir := remote.checkout(commit)
		group.Go(func() { won[i] = remote.plan(dir, "2026-07-01T22:00:00Z") })
	}
	group.Wait()
	slices.Sort(won)
	if want := []string{"", "", "nightly-2026-07-02"}; !slices.Equal(won, want) {
		t.Fatalf("winners %q", won)
	}
}

func TestFailedNightlyLeavesTheDayToTheNextCommit(t *testing.T) {
	const ver, passed = "nightly-2026-12-25", "2026-12-25T10:00:00Z"
	remote, commits := newNightlyRemote(t)
	first, second := remote.checkout(commits[0]), remote.checkout(commits[1])
	remote.plan(first, passed)
	remote.tag(first, ver)
	if calls := remote.finish(first, ver, "failure"); !strings.Contains(calls, "release delete "+ver) {
		t.Fatalf("the prerelease stays: %s", calls)
	}
	if refs := remote.refs(); refs != "" {
		t.Fatalf("after a failure: %s", refs)
	}
	if got := remote.plan(second, passed); got != ver {
		t.Fatalf("next commit: %q", got)
	}
	remote.tag(second, ver)
	if calls := remote.finish(first, ver, "failure"); strings.Contains(calls, "release") {
		t.Fatalf("a restarted run withdrew the nightly of another commit: %s", calls)
	}
	if refs := remote.refs(); refs != "refs/nightly/2026-12-25\nrefs/tags/"+ver {
		t.Fatalf("another commit lost its nightly: %s", refs)
	}
}

func TestNightlyWaitsForEveryCheck(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Needs any    `yaml:"needs"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	plan := workflow.Jobs["nightly_plan"]
	needs, _ := plan.Needs.([]any)
	for name := range workflow.Jobs {
		if (name == "test" || strings.HasPrefix(name, "helper_") && name != "helper_withdraw") && !slices.Contains(needs, any(name)) {
			t.Errorf("the nightly does not wait for %s", name)
		}
	}
	for _, condition := range []string{"event_name == 'push'", "ref == 'refs/heads/main'", "needs.test.result == 'success'", "!contains(needs.*.result, 'failure')"} {
		if !strings.Contains(plan.If, condition) {
			t.Errorf("the nightly starts without %s", condition)
		}
	}
	finish := workflow.Jobs["nightly_finish"]
	if needs, _ := finish.Needs.([]any); !slices.Contains(needs, any("nightly_smoke")) || !strings.Contains(string(data), "RESULT: ${{ needs.nightly_smoke.result }}") {
		t.Error("a nightly without a working vault stays published")
	}
	for _, name := range []string{"candidate_smoke", "post_release_smoke", "rollback"} {
		if !strings.Contains(workflow.Jobs[name].If, "github.event_name == 'workflow_dispatch'") {
			t.Errorf("%s runs for a nightly", name)
		}
	}
}

package test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/shellscope"
)

func TestShellScope(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell syntax")
	}
	const readOnly, unknown, commits = "read-only", "unknown", "commits"
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]string{
		`grep -rn 'a > b' internal | head -5`:                                                       readOnly,
		`git status --short; git log --oneline -3 2>&1`:                                             readOnly,
		`export PATH="$PATH:/usr/local/go/bin"; go build ./... && go test ./... 2>&1`:               readOnly,
		`(cd gui && npm test) > /dev/null 2>&1`:                                                     readOnly,
		`for f in $(git ls-files '*.go'); do wc -l "$f"; done`:                                      readOnly,
		`sed -n '1,5p' a.go; awk '{print $1}' a.go`:                                                 readOnly,
		`git ls-files '*.go' | xargs gofmt -l`:                                                      readOnly,
		`d=$(mktemp -d); trap 'rm -rf "$d"' EXIT; git archive HEAD | tar -x -C "$d"; cd "$d"; make`: readOnly,
		`find . -name '*.go' -exec grep -l x {} \;`:                                                 readOnly,
		`go test ./... | tail -5; echo "${PIPESTATUS[0]}"`:                                          readOnly,
		`cd gui && node --test tests/a.test.mjs`:                                                    readOnly,
		`git stash list; git worktree list`:                                                         readOnly,
		`git stash`:                                                                                 unknown,
		"cat <<'EOF'\nrm -rf internal\nEOF":                                                         readOnly,
		`git add a.go && git commit -q -m 'x > y'`:                                                  commits,
		`echo x > a.txt`: "a.txt",
		`cd gui && sed -i 's/a/b/' src/a.ts && npm test`: "gui/src/a.ts",
		`(cd gui; true); touch b.txt`:                    "b.txt",
		`gofmt -w internal/a.go test/b.go; go vet ./...`: "internal/a.go test/b.go",
		"cat > note.md <<'EOF'\n# $(x)\nEOF":             unknown,
		"cat > note.md <<'EOF'\n# title\nEOF":            "note.md",
		`mv a.txt docs/b.txt`:                            "a.txt docs/b.txt",
		`cp a.txt docs/`:                                 "docs",
		`rm docs/*.tmp`:                                  "docs",
		`touch ~/x.txt`:                                  filepath.Join(home, "x.txt"),
		`rm *.tmp`:                                       unknown,
		`gofmt -w .`:                                     unknown,
		`python3 fix.py`:                                 unknown,
		`make build`:                                     unknown,
		`echo x > "$target"`:                             unknown,
		`cd "$somewhere" && touch a.txt`:                 unknown,
		`git checkout -- a.go`:                           unknown,
		`git ls-files | xargs sed -i 's/a/b/'`:           unknown,
		`find . -name '*.tmp' -delete`:                   unknown,
		`echo "$(rm a.txt)"`:                             "a.txt",
		`d=$(mktemp -d); cd "$d"; make -C "$OLDPWD"`:     unknown,
		`go test ./... -update`:                          unknown,
		`bash -c 'echo x > a.txt'`:                       "a.txt",
		`"$tool" run`:                                    unknown,
		`echo 'unfinished`:                               unknown,
		`f() { rm a; }; f`:                               unknown,
	} {
		t.Run(command, func(t *testing.T) {
			root := t.TempDir()
			scope := shellscope.Analyze(root, command)
			got := ""
			switch {
			case scope.Unknown:
				got = unknown
			case scope.ReadOnly():
				got = readOnly
			case len(scope.Paths) == 0:
				got = commits
			default:
				var names []string
				for _, path := range scope.Paths {
					if name, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(name) {
						path = filepath.ToSlash(name)
					}
					names = append(names, path)
				}
				slices.Sort(names)
				got = strings.Join(names, " ")
			}
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

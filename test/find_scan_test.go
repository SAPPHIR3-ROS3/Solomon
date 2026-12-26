package test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func runFindForTest(t *testing.T, dir string, args map[string]any) map[string]any {
	t.Helper()
	args["intent"] = "exercise find"
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	out, err := execDeferredToolForTest(&agenttools.Env{ProjRoot: dir}, tooling.Invocation{Name: "find", Args: raw})
	if err != nil {
		t.Fatal(err)
	}
	return out.(map[string]any)
}

func TestFindContextLines(t *testing.T) {
	dir := t.TempDir()
	text := "one\ntwo\nhit a\nhit b\nfive\nsix\nseven\neight\nnine\nhit c\n"
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args map[string]any
		want []string
	}{
		{"before", map[string]any{"contextBefore": 1}, []string{"2:two", "3:hit a", "4:hit b", "9:nine", "10:hit c"}},
		{"after", map[string]any{"contextAfter": 1}, []string{"3:hit a", "4:hit b", "5:five", "10:hit c"}},
		{"both", map[string]any{"context": 1}, []string{"2:two", "3:hit a", "4:hit b", "5:five", "9:nine", "10:hit c"}},
		{"limit", map[string]any{"context": 1, "headLimit": 1}, []string{"2:two", "3:hit a", "4:hit b"}},
		{"none", map[string]any{}, []string{"3:hit a", "4:hit b", "10:hit c"}},
	}
	for _, multiline := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				args := map[string]any{"pattern": "hit", "files": false, "multiline": multiline}
				for key, value := range tc.args {
					args[key] = value
				}
				want := "a.txt:" + strings.Join(tc.want, "\na.txt:")
				if got := runFindForTest(t, dir, args)["output"]; got != want {
					t.Fatalf("multiline=%v got:\n%v\nwant:\n%v", multiline, got, want)
				}
			})
		}
	}
}

func TestFindMultilineMatchesAcrossLines(t *testing.T) {
	dir := t.TempDir()
	text := "start\r\nfunc a(\r\n\tb int,\r\n) {}\r\nend\r\n"
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"pattern": "func a\\(.*?\\)", "files": false, "multiline": true}
	want := "a.txt:2:func a(\na.txt:3:\tb int,\na.txt:4:) {}"
	if got := runFindForTest(t, dir, args)["output"]; got != want {
		t.Fatalf("got:\n%v\nwant:\n%v", got, want)
	}
	args["outputMode"] = "count"
	if got := runFindForTest(t, dir, args)["output"]; got != "a.txt:1" {
		t.Fatalf("count: %v", got)
	}
}

func TestFindFilesLimitKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for i, name := range []string{"newest.go", "middle.go", "oldest.go"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		stamp := now.Add(-time.Duration(i) * time.Hour)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	got := runFindForTest(t, dir, map[string]any{"pattern": "*.go", "files": true, "headLimit": 2})["matches"]
	if want := []string{"newest.go", "middle.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

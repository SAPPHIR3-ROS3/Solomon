//go:build ignore

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
)

const defaultOut = "docs/loc-history.svg"

var skipDirs = map[string]bool{
	"node_modules": true,
	"dist":         true,
	"bundle":       true,
	"bin":          true,
	".github":      true,
	".test":        true,
}

var skipPrefixes = []string{"tui/", "tui prototipe/", "gui/wailsjs/"}

type sourceArea int

const (
	noArea sourceArea = iota
	serverArea
	guiArea
	tuiArea
	testArea
	areaCount
)

type commitStat [areaCount]int

func (s commitStat) total() int {
	return s[serverArea] + s[guiArea] + s[tuiArea] + s[testArea]
}

func main() {
	out := defaultOut
	maxCommits := 0
	repo := "."
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "-out":
			i++
			if i >= len(os.Args) {
				fatal("missing value for -out")
			}
			out = os.Args[i]
		case "-max-commits":
			i++
			if i >= len(os.Args) {
				fatal("missing value for -max-commits")
			}
			n, err := strconv.Atoi(os.Args[i])
			if err != nil || n < 1 {
				fatal("invalid -max-commits")
			}
			maxCommits = n
		case "-repo":
			i++
			if i >= len(os.Args) {
				fatal("missing value for -repo")
			}
			repo = os.Args[i]
		case "-h", "--help":
			usage()
			return
		default:
			fatal("unknown argument: " + os.Args[i])
		}
	}

	root, err := gitDir(repo, "rev-parse", "--show-toplevel")
	if err != nil {
		fatal(err)
	}
	repo = strings.TrimSpace(root)

	stats, err := collectStats(repo, maxCommits)
	if err != nil {
		fatal(err)
	}
	if len(stats) == 0 {
		fatal("no commits found")
	}

	if err := writeChart(out, stats); err != nil {
		fatal(err)
	}
	last := stats[len(stats)-1]
	fmt.Printf("wrote %s (%d commits, %d LOC: %d daemon/server, %d GUI, %d TUI, %d tests)\n", out, len(stats), last.total(), last[serverArea], last[guiArea], last[tuiArea], last[testArea])
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage: go run scripts/loc_chart.go scripts/loc_chart_render.go [options]

Counts physical source lines grouped into daemon/server and shared code, GUI, terminal UI, and tests.
Skips TUI 2.0, generated Wails bindings, build directories, and production integrations/.

options:
  -out path          output SVG (default %s)
  -max-commits N     only the last N commits
  -repo path         git repository root (default .)
`, defaultOut)
}

func fatal(msg interface{}) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func gitDir(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

func gitLines(dir string, args ...string) ([]string, error) {
	s, err := gitDir(dir, args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return lines, sc.Err()
}

func collectStats(repo string, maxCommits int) ([]commitStat, error) {
	all, err := gitLines(repo, "rev-list", "--reverse", "HEAD")
	if err != nil {
		return nil, err
	}
	hashes := all
	if maxCommits > 0 && len(hashes) > maxCommits {
		hashes = hashes[len(hashes)-maxCommits:]
	}

	cache := make(map[string]int)
	stats := make([]commitStat, 0, len(hashes))
	for i, commit := range hashes {
		stat, err := commitLines(repo, commit, cache)
		if err != nil {
			return nil, fmt.Errorf("commit %.7s: %w", commit, err)
		}
		stats = append(stats, stat)
		fmt.Fprintf(os.Stderr, "%d/%d commits\r", i+1, len(hashes))
	}
	fmt.Fprintln(os.Stderr)
	return stats, nil
}

func commitLines(repo, commit string, cache map[string]int) (stat commitStat, err error) {
	entries, err := gitDir(repo, "ls-tree", "-r", "-z", commit)
	if err != nil {
		return commitStat{}, err
	}
	unseen := make(map[string]struct{})
	files := make(map[string]string)
	for entry := range strings.SplitSeq(entries, "\x00") {
		header, file, ok := strings.Cut(entry, "\t")
		if !ok || classifySource(file) == noArea {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		hash := fields[2]
		files[file] = hash
		if _, ok := cache[hash]; !ok {
			unseen[hash] = struct{}{}
		}
	}
	hashes := make([]string, 0, len(unseen))
	for hash := range unseen {
		hashes = append(hashes, hash)
	}
	counts, err := batchLineCounts(repo, hashes)
	if err != nil {
		return commitStat{}, err
	}
	for hash, count := range counts {
		cache[hash] = count
	}
	for file, hash := range files {
		stat[classifySource(file)] += cache[hash]
	}
	return stat, nil
}

func batchLineCounts(repo string, paths []string) (map[string]int, error) {
	out := make(map[string]int, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = repo
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		w := bufio.NewWriter(stdin)
		for _, p := range paths {
			fmt.Fprintln(w, p)
		}
		w.Flush()
		stdin.Close()
	}()

	br := bufio.NewReader(stdout)
	for _, path := range paths {
		hdr, err := br.ReadString('\n')
		if err != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		hdr = strings.TrimSpace(hdr)
		if strings.HasSuffix(hdr, " missing") {
			continue
		}
		parts := strings.Fields(hdr)
		if len(parts) < 3 || parts[1] != "blob" {
			continue
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 {
			_ = cmd.Wait()
			return nil, fmt.Errorf("%s: bad cat-file size %q", path, hdr)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(br, data); err != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if _, err := br.ReadByte(); err != nil {
			_ = cmd.Wait()
			return nil, fmt.Errorf("%s: trailing newline: %w", path, err)
		}
		out[path] = lineCount(data)
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

func lineCount(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}

func classifySource(file string) sourceArea {
	for _, prefix := range skipPrefixes {
		if strings.HasPrefix(file, prefix) {
			return noArea
		}
	}
	isTest := strings.HasPrefix(file, "gui/e2e/")
	for segment := range strings.SplitSeq(file, "/") {
		if skipDirs[segment] {
			return noArea
		}
		isTest = isTest || segment == "test" || segment == "tests"
	}
	base := path.Base(file)
	isTest = isTest || strings.HasSuffix(base, "_test.go") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
	ext := strings.ToLower(path.Ext(base))
	if isTest {
		switch ext {
		case ".go", ".ts", ".tsx", ".css", ".html", ".js", ".mjs", ".cjs", ".py":
			return testArea
		}
		return noArea
	}
	if strings.HasPrefix(file, "integrations/") {
		return noArea
	}
	if strings.HasPrefix(file, "gui/") {
		switch ext {
		case ".go", ".ts", ".tsx", ".css", ".html":
			return guiArea
		}
		return noArea
	}
	if ext != ".go" && ext != ".ts" {
		return noArea
	}
	for _, prefix := range []string{"internal/agent/runtime/repl", "internal/agent/runtime/multiline/", "internal/agent/runtime/btw/", "internal/termcolor/", "internal/terminalmedia/", "cmd/solomon/daemon_tui"} {
		if strings.HasPrefix(file, prefix) {
			return tuiArea
		}
	}
	return serverArea
}

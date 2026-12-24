package test

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/compression"
)

var omittedLines = regexp.MustCompile(`^\[\.\.\. (\d+) lines omitted, (\d+)-(\d+) \.\.\.\]$`)

func requireLog(t *testing.T, lines []string, query compression.Query) compression.Result {
	t.Helper()
	result, ok := compression.Compress(strings.Join(lines, "\n"), query)
	if !ok || result.Kind != compression.KindLog {
		t.Fatalf("expected a compressed log, got ok=%v kind=%q", ok, result.Kind)
	}
	next := 1
	for _, line := range strings.Split(result.Text, "\n") {
		parts := omittedLines.FindStringSubmatch(line)
		if parts == nil {
			if next > len(lines) || line != strings.TrimRight(lines[next-1], " \t\r") {
				t.Fatalf("line %d does not match the original: %q", next, line)
			}
			next++
			continue
		}
		first, _ := strconv.Atoi(parts[2])
		last, _ := strconv.Atoi(parts[3])
		if first != next {
			t.Fatalf("marker starts at %d, want %d", first, next)
		}
		next = last + 1
	}
	if next != len(lines)+1 {
		t.Fatalf("lines accounted for: %d of %d", next-1, len(lines))
	}
	if result.Kept > 110 {
		t.Fatalf("kept %d lines", result.Kept)
	}
	return result
}

func requireText(t *testing.T, text string, wanted ...string) {
	t.Helper()
	for _, want := range wanted {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestCompressionLogsGoTest(t *testing.T) {
	var lines []string
	for i := range 300 {
		lines = append(lines, fmt.Sprintf("=== RUN   TestCase%d", i))
		if i == 140 {
			lines = append(lines, "    ledger_test.go:52: balance mismatch", "        got:  12", "        want: 15", "--- FAIL: TestCase140 (0.02s)")
			continue
		}
		lines = append(lines, fmt.Sprintf("--- PASS: TestCase%d (0.00s)", i))
	}
	lines = append(lines, "FAIL", "FAIL\texample.com/ledger\t1.204s", "ok  \texample.com/other\t0.100s", "FAIL")
	result := requireLog(t, lines, compression.Query{})
	requireText(t, result.Text, "ledger_test.go:52: balance mismatch", "got:  12", "want: 15", "--- FAIL: TestCase140", "FAIL\texample.com/ledger")
	if result.Kept > 60 {
		t.Fatalf("kept %d lines for one failure", result.Kept)
	}
}

func TestCompressionLogsPytest(t *testing.T) {
	lines := []string{"============================= test session starts ==============================", "collected 200 items", ""}
	for i := range 200 {
		state := "PASSED"
		if i%50 == 7 {
			state = "FAILED"
		}
		lines = append(lines, fmt.Sprintf("tests/test_error_api.py::test_case_%d %s [%3d%%]", i, state, i/2))
	}
	lines = append(lines, "", "=================================== FAILURES ===================================", "_______________ test_case_7 _______________", "", "    def test_case_7():", ">       assert total() == 3", "E       assert 4 == 3", "", "tests/test_error_api.py:12: AssertionError", "=========================== short test summary info ============================")
	for i := 7; i < 200; i += 50 {
		lines = append(lines, fmt.Sprintf("FAILED tests/test_error_api.py::test_case_%d - assert 4 == 3", i))
	}
	lines = append(lines, "======================== 4 failed, 196 passed in 1.20s =========================")
	result := requireLog(t, lines, compression.Query{})
	requireText(t, result.Text, "E       assert 4 == 3", ">       assert total() == 3", "tests/test_error_api.py:12: AssertionError", "4 failed, 196 passed")
}

func TestCompressionLogsCollapseTraces(t *testing.T) {
	var lines []string
	for i := range 80 {
		lines = append(lines, fmt.Sprintf("2026-01-02 10:00:%02d INFO request %d served", i%60, i))
	}
	lines = append(lines, "2026-01-02 10:02:00 WARN retry 1", "2026-01-02 10:02:01 WARN retry 2", "Traceback (most recent call last):")
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("  File \"/usr/lib/python3/site-packages/web/f%d.py\", line %d, in call", i, i+1), "    return next(request)")
	}
	lines = append(lines, "  File \"/srv/app/ledger.py\", line 88, in post", "    raise LedgerError(\"closed\")", "ledger.LedgerError: closed", "2026-01-02 10:02:02 INFO done")
	result := requireLog(t, lines, compression.Query{})
	requireText(t, result.Text, "Traceback (most recent call last):", "/srv/app/ledger.py\", line 88", "raise LedgerError", "ledger.LedgerError: closed", "WARN retry 2")
	if strings.Contains(result.Text, "web/f20.py") {
		t.Error("library frames were not collapsed")
	}
}

func TestCompressionLogsGoPanic(t *testing.T) {
	var lines []string
	for i := range 60 {
		lines = append(lines, fmt.Sprintf("2026/01/02 10:00:%02d served %d", i, i))
	}
	lines = append(lines, "panic: ledger closed", "", "goroutine 7 [running]:", "example.com/ledger.(*Book).Post(0xc000010000)", "\t/srv/ledger/book.go:41 +0x1d")
	for i := range 20 {
		lines = append(lines, fmt.Sprintf("runtime.call%d(0x1)", i), fmt.Sprintf("\t/usr/local/go/src/runtime/asm.go:%d +0x5", i))
	}
	lines = append(lines, "main.main()", "\t/srv/ledger/main.go:9 +0x2f", "exit status 2")
	result := requireLog(t, lines, compression.Query{})
	requireText(t, result.Text, "panic: ledger closed", "goroutine 7 [running]:", "/srv/ledger/book.go:41", "/srv/ledger/main.go:9", "exit status 2")
}

func TestCompressionLogsUseTheQuery(t *testing.T) {
	var lines []string
	for i := range 400 {
		lines = append(lines, fmt.Sprintf("2026-01-02 10:00:%02d INFO worker finished job number %d", i%60, i))
	}
	lines[222] = "2026-01-02 10:00:42 INFO rebuilt the invoice ledger"
	lines[301] = "2026-01-02 10:00:01 INFO wrote /var/data/book.db"
	result := requireLog(t, lines, compression.Query{Message: "perche' /var/data/book.db cambia?", Intent: "Inspect the invoice ledger rebuild"})
	requireText(t, result.Text, lines[222], lines[301])
	if result.Variant != compression.VariantBM25 {
		t.Fatalf("variant %q", result.Variant)
	}
}

func TestCompressionLogsTAP(t *testing.T) {
	lines := []string{"TAP version 13"}
	for i := 1; i <= 120; i++ {
		name := fmt.Sprintf("panel %d reports an error", i)
		lines = append(lines, "# Subtest: "+name)
		if i == 70 {
			lines = append(lines, fmt.Sprintf("not ok %d - %s", i, name), "  ---", "  duration_ms: 1.5", "  failureType: 'testCodeFailure'", "  error: 'Expected 3 panels'", "  ...")
			continue
		}
		lines = append(lines, fmt.Sprintf("ok %d - %s", i, name), "  ---", fmt.Sprintf("  duration_ms: %d.5", i), "  ...")
	}
	lines = append(lines, "1..120", "# tests 120", "# pass 119", "# fail 1", "# skipped 0")
	result := requireLog(t, lines, compression.Query{Message: "why does the test fail"})
	requireText(t, result.Text, "not ok 70", "error: 'Expected 3 panels'", "# pass 119", "# fail 1")
	if result.Kept > 60 {
		t.Fatalf("kept %d lines for one failure", result.Kept)
	}
}

func TestCompressionLogsIgnoreCommonWords(t *testing.T) {
	var lines []string
	for i := range 300 {
		lines = append(lines, fmt.Sprintf("2026-01-02 10:00:%02d INFO test %d started", i%60, i))
	}
	result := requireLog(t, lines, compression.Query{Message: "run the test"})
	if result.Kept > 40 || result.Variant != compression.VariantUniform {
		t.Fatalf("kept %d lines with %q", result.Kept, result.Variant)
	}
}

func TestCompressionLogsIgnoreNegatedErrors(t *testing.T) {
	var lines []string
	for i := range 500 {
		lines = append(lines, fmt.Sprintf("2026-01-02 10:00:%02d INFO batch %d finished with 0 errors", i%60, i))
	}
	lines[250] = "2026-01-02 10:00:10 ERROR batch 250 lost"
	result := requireLog(t, lines, compression.Query{})
	requireText(t, result.Text, lines[249], lines[250], lines[251])
	if result.Kept > 40 {
		t.Fatalf("kept %d lines", result.Kept)
	}
}

func TestCompressionSearchKeepsEveryPosition(t *testing.T) {
	var lines []string
	want := map[string]bool{}
	for file := range 40 {
		for i := range 1 + file {
			number := 3 + i*(1+file%3)
			lines = append(lines, fmt.Sprintf("internal/pkg%d/file.go:%d:\tcall%d(value%d)", file, number, file, i))
			want[fmt.Sprintf("internal/pkg%d/file.go:%d", file, number)] = true
		}
	}
	result, ok := compression.Compress(strings.Join(lines, "\n"), compression.Query{Message: "where is call37 used with value30"})
	if !ok || result.Kind != compression.KindSearch {
		t.Fatalf("ok=%v kind=%q", ok, result.Kind)
	}
	got := map[string]bool{}
	path, shown := "", 0
	single := regexp.MustCompile(`^(\S+\.go):(\d+):`)
	add := func(numbers string) {
		for _, part := range strings.Split(numbers, ", ") {
			first, last, isRange := strings.Cut(part, "-")
			if !isRange {
				last = first
			}
			from, _ := strconv.Atoi(first)
			to, _ := strconv.Atoi(last)
			for number := from; number <= to; number++ {
				got[fmt.Sprintf("%s:%d", path, number)] = true
			}
		}
	}
	for _, line := range strings.Split(result.Text, "\n") {
		if parts := single.FindStringSubmatch(line); parts != nil {
			path = parts[1]
			add(parts[2])
			shown++
		} else if before, numbers, ok := strings.Cut(line, ": lines "); ok {
			path = before
			add(numbers)
		} else if numbers, ok := strings.CutPrefix(line, "also lines "); ok {
			add(numbers)
		} else if strings.HasSuffix(line, ".go:") {
			path = strings.TrimSuffix(line, ":")
		} else {
			number, _, _ := strings.Cut(line, ":")
			add(number)
			shown++
		}
	}
	if len(got) != len(want) {
		t.Fatalf("positions %d, want %d", len(got), len(want))
	}
	for position := range want {
		if !got[position] {
			t.Fatalf("missing %s", position)
		}
	}
	if shown != 100 || result.Kept != 100 {
		t.Fatalf("shown %d, kept %d", shown, result.Kept)
	}
	requireText(t, result.Text, "call37(value30)")
}

func TestCompressionLeavesOtherTextAlone(t *testing.T) {
	source, err := os.ReadFile("compression_text_test.go")
	if err != nil {
		t.Fatal(err)
	}
	prose := strings.Repeat("The error was described in a long paragraph about ledgers.\n", 80)
	diff := "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n" + strings.Repeat("+\treturn fmt.Errorf(\"failed\")\n", 80)
	for name, text := range map[string]string{"source": string(source), "prose": prose, "diff": diff, "short": "[1,2,3]"} {
		if result, ok := compression.Compress(text, compression.Query{}); ok {
			t.Errorf("%s was compressed as %s", name, result.Kind)
		}
	}
}

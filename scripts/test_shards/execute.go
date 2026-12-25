package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

type testResult struct {
	name, action string
	elapsed      float64
	output       strings.Builder
}

type groupResult struct {
	group group
	tests []*testResult
	log   []byte
	err   error
}

func execute(groups []group, opts options) []groupResult {
	results := make([]groupResult, len(groups))
	queue := make(chan int)
	var workers sync.WaitGroup
	for range min(opts.workers, len(groups)) {
		workers.Go(func() {
			for i := range queue {
				results[i] = groups[i].run(opts.timeout)
			}
		})
	}
	for i := range groups {
		queue <- i
	}
	close(queue)
	workers.Wait()
	return results
}

func (g group) run(timeout time.Duration) groupResult {
	args := []string{"tool", "test2json", "-t", "-p", g.suite.path, g.suite.binary, "-test.v=test2json", "-test.paniconexit0",
		"-test.timeout=" + timeout.String(), "-test.run=^(" + strings.Join(g.tests, "|") + ")$"}
	command := exec.Command("go", args...)
	command.Dir = g.suite.dir
	output, err := command.CombinedOutput()
	result := groupResult{group: g, log: output, err: err}
	result.parse()
	return result
}

// parse collects what each test printed. Tests that never finished keep an
// empty action: they were running when the process stopped.
func (r *groupResult) parse() {
	byName := map[string]*testResult{}
	for line := range bytes.Lines(r.log) {
		var event struct {
			Action, Test, Output string
			Elapsed              float64
		}
		if json.Unmarshal(line, &event) != nil || event.Test == "" {
			continue
		}
		name, _, nested := strings.Cut(event.Test, "/")
		test := byName[name]
		if test == nil {
			test = &testResult{name: name}
			byName[name] = test
			r.tests = append(r.tests, test)
		}
		test.output.WriteString(event.Output)
		if !nested && slices.Contains([]string{"pass", "fail", "skip"}, event.Action) {
			test.action, test.elapsed = event.Action, event.Elapsed
		}
	}
	if r.err == nil {
		for _, name := range r.group.tests {
			if test := byName[name]; test == nil || test.action == "" {
				r.err = fmt.Errorf("%s did not run", name)
				return
			}
		}
	}
}

// text is the output of the process without the test2json envelope.
func (r *groupResult) text() string {
	var text strings.Builder
	for line := range bytes.Lines(r.log) {
		var event struct{ Output string }
		if json.Unmarshal(line, &event) != nil {
			text.Write(line)
			continue
		}
		text.WriteString(event.Output)
	}
	return text.String()
}

func report(results []groupResult, built, total time.Duration) error {
	var tests []*testResult
	var failed []string
	skipped := 0
	for _, result := range results {
		tests = append(tests, result.tests...)
		explained := false
		for _, test := range result.tests {
			switch test.action {
			case "skip":
				skipped++
			case "fail":
				explained = true
				failed = append(failed, test.name)
				fmt.Printf("\n%s", test.output.String())
			}
		}
		if result.err != nil && !explained {
			failed = append(failed, fmt.Sprintf("%s, tests from %s: %v", result.group.suite.path, result.group.tests[0], result.err))
			fmt.Printf("\n%s", result.text())
		}
	}
	slices.SortFunc(tests, func(a, b *testResult) int {
		if a.elapsed > b.elapsed {
			return -1
		}
		return 1
	})
	fmt.Println("\nSlowest tests:")
	for _, test := range tests[:min(15, len(tests))] {
		fmt.Printf("%7.1fs %s\n", test.elapsed, test.name)
	}
	fmt.Printf("\n%d tests, %d skipped, %d failed, %s (%s to build)\n", len(tests), skipped, len(failed), total.Round(time.Second), built.Round(time.Second))
	if len(failed) > 0 {
		return fmt.Errorf("failed:\n  %s", strings.Join(failed, "\n  "))
	}
	return nil
}

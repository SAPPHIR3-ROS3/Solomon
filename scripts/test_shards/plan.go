package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Tests of one file stay together, because they often share a prepared binary.
const testsPerGroup = 20

type group struct {
	suite suite
	tests []string
}

// plan returns the groups of one part. The parts are disjoint and together hold
// every test that the binaries list. The largest suite is divided; the others
// run whole in the first part, since they change settings of the computer.
func plan(suites []suite, opts options) ([]group, error) {
	listed := make([][]string, len(suites))
	largest := 0
	for i, s := range suites {
		tests, err := s.list()
		if err != nil {
			return nil, err
		}
		if opts.skip != nil {
			tests = slices.DeleteFunc(tests, opts.skip.MatchString)
		}
		if listed[i] = tests; len(tests) > len(listed[largest]) {
			largest = i
		}
	}
	var groups []group
	for i, s := range suites {
		if i != largest && opts.part == 1 && len(listed[i]) > 0 {
			groups = append(groups, group{suite: s, tests: listed[i]})
		}
	}
	if len(listed[largest]) == 0 {
		return nil, fmt.Errorf("no tests to run")
	}
	files, err := suites[largest].testFiles()
	if err != nil {
		return nil, err
	}
	for i, tests := range divide(listed[largest], files) {
		if i%opts.parts == opts.part-1 {
			groups = append(groups, group{suite: suites[largest], tests: tests})
		}
	}
	return groups, nil
}

func divide(tests []string, files map[string]string) [][]string {
	tests = slices.Clone(tests)
	slices.SortStableFunc(tests, func(a, b string) int { return strings.Compare(files[a], files[b]) })
	var groups [][]string
	var current []string
	for i, test := range tests {
		if len(current) >= testsPerGroup && files[test] != files[tests[i-1]] {
			groups = append(groups, current)
			current = nil
		}
		current = append(current, test)
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups
}

func (s suite) command(args ...string) *exec.Cmd {
	command := exec.Command(s.binary, args...)
	command.Dir = s.dir
	return command
}

var testName = regexp.MustCompile(`^(Test|Example|Fuzz)\w*$`)

func (s suite) list() ([]string, error) {
	command := s.command("-test.list=.")
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("list the tests of %s: %w", s.path, err)
	}
	var tests []string
	for line := range strings.Lines(string(output)) {
		if name := strings.TrimSpace(line); testName.MatchString(name) {
			tests = append(tests, name)
		}
	}
	return tests, nil
}

var testFunction = regexp.MustCompile(`(?m)^func ((?:Test|Example|Fuzz)\w*)\(`)

func (s suite) testFiles() (map[string]string, error) {
	files := map[string]string{}
	for _, name := range s.files {
		source, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil {
			return nil, err
		}
		for _, match := range testFunction.FindAllSubmatch(source, -1) {
			files[string(match[1])] = name
		}
	}
	return files, nil
}

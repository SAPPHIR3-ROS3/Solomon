// Command test_shards runs one part of the Go test suite in several processes.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// The race detector makes these packages of the WASM compiler ten times
// slower. They only compute: they start no goroutine and share no memory with
// Solomon. Packages that use sync must stay instrumented, because the linker
// can pick their copy of a generic function for the whole program.
var withoutRace = []string{
	"-gcflags=github.com/tetratelabs/wazero/internal/engine/wazevo/backend/...=-race=false",
	"-gcflags=github.com/tetratelabs/wazero/internal/engine/wazevo/ssa=-race=false",
}

type options struct {
	part, parts, workers int
	race                 bool
	dir                  string
	skip                 *regexp.Regexp
	timeout              time.Duration
}

func main() {
	var opts options
	part := flag.String("part", "1/1", "part of the suite to run, such as 2/3")
	flag.IntVar(&opts.workers, "workers", runtime.NumCPU(), "test processes that run together")
	flag.BoolVar(&opts.race, "race", false, "enable the race detector")
	flag.StringVar(&opts.dir, "dir", "", "keep the test binaries in this folder")
	flag.DurationVar(&opts.timeout, "timeout", 10*time.Minute, "limit of each test process")
	skip := flag.String("skip", "", "leave out the tests that match this expression")
	flag.Parse()
	if *skip != "" {
		expression, err := regexp.Compile(*skip)
		if err != nil {
			fmt.Fprintln(os.Stderr, "test_shards: invalid -skip:", err)
			os.Exit(2)
		}
		opts.skip = expression
	}
	if n, err := fmt.Sscanf(*part, "%d/%d", &opts.part, &opts.parts); n != 2 || err != nil || opts.part < 1 || opts.part > opts.parts || opts.workers < 1 {
		fmt.Fprintf(os.Stderr, "test_shards: invalid -part %q or -workers %d\n", *part, opts.workers)
		os.Exit(2)
	}
	if err := run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "test_shards:", err)
		os.Exit(1)
	}
}

func run(opts options) error {
	started := time.Now()
	if opts.dir == "" {
		dir, err := os.MkdirTemp("", "solomon-test-shards-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		opts.dir = dir
	}
	suites, err := build(opts)
	if err != nil {
		return err
	}
	groups, err := plan(suites, opts)
	if err != nil {
		return err
	}
	built := time.Since(started)
	if runtime.GOOS == "linux" {
		temporary, err := os.MkdirTemp("", "st")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temporary)
		if err := os.Setenv("TMPDIR", temporary); err != nil {
			return err
		}
	}
	results := execute(groups, opts)
	return report(results, built, time.Since(started))
}

type suite struct {
	path, dir, binary string
	files             []string
}

func build(opts options) ([]suite, error) {
	list := exec.Command("go", "list", "-f", `{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}|{{.Dir}}|{{join .TestGoFiles ","}},{{join .XTestGoFiles ","}}{{end}}`, "./...")
	list.Stderr = os.Stderr
	output, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("list the test packages: %w", err)
	}
	var suites []suite
	for line := range strings.Lines(string(output)) {
		fields := strings.SplitN(strings.TrimSpace(line), "|", 3)
		if len(fields) != 3 {
			continue
		}
		binary := filepath.Join(opts.dir, fmt.Sprintf("suite%d.test", len(suites)))
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		files := slices.DeleteFunc(strings.Split(fields[2], ","), func(name string) bool { return name == "" })
		slices.Sort(files)
		suites = append(suites, suite{path: fields[0], dir: fields[1], binary: binary, files: files})
	}
	if len(suites) == 0 {
		return nil, fmt.Errorf("no test packages")
	}
	errs := make([]error, len(suites))
	var group sync.WaitGroup
	for i, s := range suites {
		args := []string{"test", "-c", "-o", s.binary}
		if opts.race {
			args = append(append(args, "-race"), withoutRace...)
		}
		group.Go(func() {
			if output, err := exec.Command("go", append(args, s.path)...).CombinedOutput(); err != nil {
				errs[i] = fmt.Errorf("build %s: %w\n%s", s.path, err, output)
			}
		})
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return suites, nil
}

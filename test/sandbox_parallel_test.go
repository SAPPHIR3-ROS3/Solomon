package test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agenttools "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/host"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/run"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

type pathCaller struct {
	mu     sync.Mutex
	paths  []string
	active atomic.Int32
	peak   atomic.Int32
	hold   time.Duration
}

func (p *pathCaller) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	var a struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &a)
	p.mu.Lock()
	p.paths = append(p.paths, a.Path)
	p.mu.Unlock()
	now := p.active.Add(1)
	defer p.active.Add(-1)
	for {
		peak := p.peak.Load()
		if now <= peak || p.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	if p.hold > 0 {
		select {
		case <-time.After(p.hold):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return json.Marshal(map[string]any{"content": "content of " + a.Path})
}

func (p *pathCaller) count(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, seen := range p.paths {
		if seen == path {
			n++
		}
	}
	return n
}

func runScript(t *testing.T, caller host.ToolCaller, cfg run.Config, src string) (string, error) {
	t.Helper()
	wasm, err := compile.BuildWASM(compile.Options{Source: src})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rn, err := run.NewRunner(ctx, &host.CountingCaller{Inner: caller, MaxCalls: 256}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rn.Close(ctx)
	return rn.Run(ctx, wasm)
}

func TestParallelReplaysPrefixAndCollectsBranches(t *testing.T) {
	caller := &pathCaller{}
	out, err := runScript(t, caller, run.Config{}, `package main

import (
	"errors"
	"fmt"
	"sdk"
)

func main() {
	seed, err := sdk.ReadFile("seed.txt", "read seed")
	if err != nil {
		panic(err)
	}
	results, err := sdk.Parallel(4, func(i int) (string, error) {
		fmt.Println("working", i)
		if i == 1 {
			return "", errors.New("branch one failed")
		}
		if i == 2 {
			panic("boom")
		}
		return sdk.ReadFile(fmt.Sprintf("f%d.txt", i), "read branch file")
	})
	if err != nil {
		panic(err)
	}
	fmt.Println("seed:", seed)
	for i, r := range results {
		fmt.Printf("result %d value=%q err=%v\n", i, r.Value, r.Err)
	}
}
`)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if n := caller.count("seed.txt"); n != 1 {
		t.Fatalf("seed read %d times, want 1 (replay must not call tools)", n)
	}
	for _, path := range []string{"f0.txt", "f3.txt"} {
		if caller.count(path) != 1 {
			t.Fatalf("%s read %d times", path, caller.count(path))
		}
	}
	for _, want := range []string{
		"[branch 0]\nworking 0",
		"[branch 3]\nworking 3",
		`result 0 value="content of f0.txt" err=<nil>`,
		"result 1 value=\"\" err=branch one failed",
		"result 2 value=\"\" err=branch 2 panicked: boom",
		`result 3 value="content of f3.txt" err=<nil>`,
		"seed: content of seed.txt",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "seed:") != 1 {
		t.Fatalf("main code after Parallel ran more than once:\n%s", out)
	}
}

func TestParallelRunsBranchesConcurrentlyWithCap(t *testing.T) {
	caller := &pathCaller{hold: 150 * time.Millisecond}
	out, err := runScript(t, caller, run.Config{}, `package main

import (
	"fmt"
	"sdk"
)

func main() {
	results, err := sdk.Parallel(12, func(i int) (int, error) {
		_, err := sdk.ReadFile(fmt.Sprintf("f%d.txt", i), "read branch file")
		return i * 2, err
	})
	if err != nil {
		panic(err)
	}
	sum := 0
	for _, r := range results {
		if r.Err != nil {
			panic(r.Err)
		}
		sum += r.Value
	}
	fmt.Println("sum", sum)
}
`)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "sum 132") {
		t.Fatalf("output = %q", out)
	}
	if peak := caller.peak.Load(); peak < 2 || peak > run.MaxActiveBranches {
		t.Fatalf("peak concurrency = %d, want 2..%d", peak, run.MaxActiveBranches)
	}
}

func TestParallelRejectsNestedCall(t *testing.T) {
	out, err := runScript(t, &pathCaller{}, run.Config{}, `package main

import (
	"fmt"
	"sdk"
)

func main() {
	results, err := sdk.Parallel(2, func(i int) (int, error) {
		_, err := sdk.Parallel(2, func(j int) (int, error) { return j, nil })
		return i, err
	})
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Println(r.Err)
	}
}
`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Count(out, "cannot be called inside a branch") != 2 {
		t.Fatalf("output = %q", out)
	}
}

func TestParallelSharedUpdateIsAtomic(t *testing.T) {
	out, err := runScript(t, &pathCaller{}, run.Config{}, `package main

import (
	"fmt"
	"sdk"
)

func main() {
	if err := sdk.SharedSet("count", 100); err != nil {
		panic(err)
	}
	results, err := sdk.Parallel(16, func(i int) (bool, error) {
		for range 5 {
			err := sdk.SharedUpdate("count", func(n int, found bool) (int, error) { return n + 1, nil })
			if err != nil {
				return false, err
			}
		}
		return true, sdk.SharedSet(fmt.Sprintf("done-%d", i), i)
	})
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		if r.Err != nil {
			panic(r.Err)
		}
	}
	n, found, err := sdk.SharedGet[int]("count")
	fmt.Println("count", n, found, err)
	last, found, _ := sdk.SharedGet[int]("done-15")
	fmt.Println("last", last, found)
	if err := sdk.SharedLock("count"); err != nil {
		panic(err)
	}
	_, err = sdk.Parallel(1, func(int) (int, error) { return 0, nil })
	fmt.Println("locked parallel:", err)
}
`)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	for _, want := range []string{"count 180 true <nil>", "last 15 true", "locked parallel: unlock shared keys before calling sdk.Parallel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRunnerTimeoutIsClearAndKeepsOutput(t *testing.T) {
	out, err := runScript(t, &pathCaller{}, run.Config{Timeout: 300 * time.Millisecond}, `package main

import "fmt"

func main() {
	fmt.Println("before loop")
	for {
	}
}
`)
	var timeout *run.TimeoutError
	if !errors.As(err, &timeout) || !strings.Contains(err.Error(), "timed out after 300ms") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "before loop") {
		t.Fatalf("partial output lost: %q", out)
	}
}

type approvalCaller struct{ wait time.Duration }

func (a approvalCaller) Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
	if hook := host.WaitHook(ctx); hook != nil {
		hook(true)
		time.Sleep(a.wait)
		hook(false)
	}
	return json.Marshal(map[string]any{"content": "approved"})
}

func TestRunnerTimeoutExcludesApprovalWaits(t *testing.T) {
	out, err := runScript(t, approvalCaller{wait: 700 * time.Millisecond}, run.Config{Timeout: 400 * time.Millisecond}, `package main

import (
	"fmt"
	"sdk"
)

func main() {
	results, err := sdk.Parallel(2, func(i int) (string, error) {
		return sdk.ReadFile("needs-approval.txt", "read after approval")
	})
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Println(r.Value, r.Err)
	}
}
`)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Count(out, "approved <nil>") != 2 {
		t.Fatalf("output = %q", out)
	}
}

func TestWorkerParallelTagsBranchRequests(t *testing.T) {
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main

import (
	"fmt"
	"sdk"
)

func main() {
	if _, err := sdk.ReadFile("main.txt", "read main"); err != nil {
		panic(err)
	}
	results, err := sdk.Parallel(3, func(i int) (string, error) {
		return sdk.ReadFile(fmt.Sprintf("b%d.txt", i), "read branch")
	})
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Println(r.Value, r.Err)
	}
}
`})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := parent.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	var mu sync.Mutex
	branches := map[string]int{}
	done, err := client.Run(ctx, wasm, "agent", func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		var a struct {
			Path string `json:"path"`
		}
		_ = json.Unmarshal(args, &a)
		mu.Lock()
		branches[a.Path] = parent.Branch(ctx)
		mu.Unlock()
		return json.Marshal(map[string]any{"content": "ok " + a.Path})
	})
	if err != nil || done.Error != "" {
		t.Fatalf("run err=%v sandbox=%q", err, done.Error)
	}
	want := map[string]int{"main.txt": 0, "b0.txt": 1, "b1.txt": 2, "b2.txt": 3}
	for path, branch := range want {
		if got, ok := branches[path]; !ok || got != branch {
			t.Fatalf("branch for %s = %d (seen %v), want %d", path, got, ok, branch)
		}
	}
	if done.ToolCalls != 4 || !strings.Contains(done.Output, "ok b2.txt <nil>") {
		t.Fatalf("done = %+v", done)
	}
}

func TestOrchestrateParallelLabelsBranchCalls(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.txt", "a0.txt", "a1.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("body of "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	parent.CloseGlobal()
	t.Cleanup(parent.CloseGlobal)
	args, _ := json.Marshal(map[string]string{"intent": "read in parallel", "source": `package main

import (
	"fmt"
	"sdk"
)

func main() {
	if _, err := sdk.ReadFile("main.txt", "read main"); err != nil {
		panic(err)
	}
	results, err := sdk.Parallel(2, func(i int) (string, error) {
		fmt.Println("branch says", i)
		return sdk.ReadFile(fmt.Sprintf("a%d.txt", i), "read branch file")
	})
	if err != nil {
		panic(err)
	}
	for _, r := range results {
		fmt.Println(r.Value, r.Err)
	}
}`})
	env := &agenttools.Env{ProjRoot: root, ParentToolCallID: "call"}
	result, err := agenttools.Exec(context.Background(), env, "agent", tooling.Invocation{Name: "orchestrate", Args: args, ToolCallID: "call"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	var out struct {
		OK     bool   `json:"ok"`
		Output string `json:"output"`
		Calls  []struct {
			ID     string `json:"id"`
			Branch *int   `json:"branch"`
		} `json:"sdk_tool_calls"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || !strings.Contains(out.Output, "[branch 1]\nbranch says 1") || !strings.Contains(out.Output, "body of a1.txt <nil>") {
		t.Fatalf("result = %s", raw)
	}
	ids := map[string]*int{}
	for _, call := range out.Calls {
		ids[call.ID] = call.Branch
	}
	if len(ids) != 3 || ids["call/sdk/1"] != nil || ids["call/sdk/b0/1"] == nil || *ids["call/sdk/b1/1"] != 1 {
		t.Fatalf("sdk calls = %s", raw)
	}
}

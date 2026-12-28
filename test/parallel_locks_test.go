package test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/approvalwait"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/fifolock"
	sandboxworker "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/worker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func waitPending(t *testing.T, broker *webaccess.Broker, chat string, n int) []webaccess.Pending {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if pending := broker.Pending(chat); len(pending) >= n {
			return pending
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("pending approvals did not reach %d: %+v", n, broker.Pending(chat))
	return nil
}

func shellApproval(command, intent string) usage.Request {
	args, _ := json.Marshal(map[string]string{"command": command, "intent": intent})
	return usage.Request{Tool: "shell", Arguments: args}
}

func TestApprovalDecisionResolvesDuplicates(t *testing.T) {
	var broker webaccess.Broker
	ctx := context.Background()
	approve := broker.UsageApprover("chat")
	results := make([]chan error, 3)
	requests := []usage.Request{shellApproval("ls", "list a"), shellApproval("ls", "list b"), shellApproval("pwd", "where")}
	for i, req := range requests {
		results[i] = make(chan error, 1)
		go func() { results[i] <- approve(ctx, req) }()
	}
	pending := waitPending(t, &broker, "chat", 3)
	var target string
	for _, p := range pending {
		if p.Command == "ls" {
			target = p.ID
			break
		}
	}
	if err := broker.Decide("chat", target, "deny", ""); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := <-results[i]; !errors.Is(err, webaccess.ErrDenied) {
			t.Fatalf("duplicate %d err = %v, want denied", i, err)
		}
	}
	rest := broker.Pending("chat")
	if len(rest) != 1 || rest[0].Command != "pwd" {
		t.Fatalf("remaining = %+v", rest)
	}
	if err := broker.Decide("chat", rest[0].ID, "once", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-results[2]; err != nil {
		t.Fatal(err)
	}
}

func TestApprovalWaitHookCoversPendingTime(t *testing.T) {
	var broker webaccess.Broker
	events := make(chan bool, 4)
	ctx := approvalwait.With(context.Background(), func(waiting bool) { events <- waiting })
	done := make(chan error, 1)
	go func() { done <- broker.UsageApprover("chat")(ctx, shellApproval("ls", "list")) }()
	pending := waitPending(t, &broker, "chat", 1)
	select {
	case waiting := <-events:
		if !waiting {
			t.Fatal("wait hook ended before it started")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("wait hook not started while pending")
	}
	if len(events) != 0 {
		t.Fatal("wait hook ended while pending")
	}
	if err := broker.Decide("chat", pending[0].ID, "once", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || <-events {
		t.Fatal("wait hook did not end exactly once after the decision")
	}
}

func TestPromptedApprovalsAreShownOneAtATime(t *testing.T) {
	var broker webaccess.Broker
	var prompts, active, peak atomic.Int32
	approve := broker.ApproverWithPrompt("chat", func(ctx context.Context, p webaccess.Pending) (string, error) {
		prompts.Add(1)
		if now := active.Add(1); now > peak.Load() {
			peak.Store(now)
		}
		time.Sleep(50 * time.Millisecond)
		active.Add(-1)
		return "once", nil
	})
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := range 4 {
		command := "ls"
		if i == 3 {
			command = "pwd"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- approve(context.Background(), webaccess.Request{Kind: "usage", Tool: "shell", Command: command}, "usage")
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("approval err: %v", err)
		}
	}
	if peak.Load() > 1 {
		t.Fatalf("prompts overlapped: peak %d", peak.Load())
	}
	if prompts.Load() > 2 {
		t.Fatalf("duplicate requests prompted %d times, want at most 2", prompts.Load())
	}
}

func TestFIFOLockServesArrivalOrder(t *testing.T) {
	var lock fifolock.Mutex
	ctx := context.Background()
	if err := lock.Lock(ctx); err != nil {
		t.Fatal(err)
	}
	var order []int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := lock.Lock(ctx); err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
			lock.Unlock()
		}()
		time.Sleep(20 * time.Millisecond)
	}
	cancelled, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := lock.Lock(cancelled); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancelled waiter err = %v", err)
	}
	lock.Unlock()
	wg.Wait()
	if len(order) != 4 || order[0] != 0 || order[1] != 1 || order[2] != 2 || order[3] != 3 {
		t.Fatalf("order = %v", order)
	}
	if err := lock.Lock(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerIgnoresStrayToolResponses(t *testing.T) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- sandboxworker.Serve(context.Background(), inR, outW) }()
	if _, err := io.WriteString(inW, `{"type":"tool_response","run_id":"old","req_id":"old-1","result":{}}`+"\n"+`{"type":"ping"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(outR).ReadString('\n')
	if err != nil || !strings.Contains(line, `"pong"`) {
		t.Fatalf("reply = %q err = %v", line, err)
	}
	inW.Close()
	if err := <-done; err != nil {
		t.Fatalf("serve err = %v", err)
	}
}

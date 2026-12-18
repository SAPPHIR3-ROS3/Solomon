package test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func waitUsagePending(t *testing.T, broker *webaccess.Broker) webaccess.Pending {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if pending := broker.Pending("chat"); len(pending) > 0 {
			return pending[0]
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("no pending request")
	return webaccess.Pending{}
}

func shellUsage(command string) usage.Request {
	args, _ := json.Marshal(map[string]any{"command": command, "intent": "check strata CLI on devbox", "trueshell": true})
	return usage.Request{Tool: "shell", Arguments: args, Host: true}
}

func firstUsagePending(t *testing.T, command string) webaccess.Pending {
	t.Helper()
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = broker.UsageApprover("chat")(ctx, shellUsage(command)) }()
	return waitUsagePending(t, &broker)
}

func TestUsageShellNetworkTargets(t *testing.T) {
	cases := []struct{ command, program, url string }{
		{`ssh -o ConnectTimeout=10 devbox "where strata & strata --help" 2>&1 | head -50`, "ssh", "tcp://devbox/"},
		{`ssh -i ~/.ssh/id root@10.0.0.5 uptime`, "ssh", "tcp://10.0.0.5/"},
		{`curl -s -H 'X: y' https://api.example.com/v1/items | jq .`, "curl", "https://api.example.com/v1/items"},
		{`curl -s example.com/health`, "curl", "http://example.com/"},
		{`cd /tmp && sudo /usr/bin/wget http://10.0.0.5:8080/file.tar`, "wget", "http://10.0.0.5:8080/file.tar"},
		{`scp ./a.txt user@devbox:/tmp/`, "scp", "tcp://devbox/"},
		{`git clone git@github.com:foo/bar.git`, "git", "tcp://github.com/"},
		{`ping -c 3 192.168.1.20`, "ping", "tcp://192.168.1.20/"},
	}
	for _, c := range cases {
		pending := firstUsagePending(t, c.command)
		if pending.Program != c.program || pending.URL != c.url || pending.Command != c.command || pending.Intent != "check strata CLI on devbox" {
			t.Errorf("%s: pending %+v", c.command, pending.Request)
		}
	}
}

func TestUsageNonNetworkCommandHasPlainSummary(t *testing.T) {
	pending := firstUsagePending(t, "echo approved")
	if pending.URL != "" || pending.Summary != "echo approved" || strings.Contains(pending.Summary, "{") {
		t.Fatalf("pending %+v", pending.Request)
	}
}

func TestUsageCommandForLinkIsBoundToExactCommand(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	approve := broker.UsageApprover("chat")
	req := shellUsage(`ssh devbox "strata status"`)
	done := make(chan error, 1)
	go func() { done <- approve(context.Background(), req) }()
	pending := waitUsagePending(t, &broker)
	if err := broker.Decide("chat", pending.ID, "link", ""); err == nil {
		t.Fatal("link scope accepted for a shell command")
	}
	if err := broker.Decide("chat", pending.ID, "command-link", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := approve(context.Background(), req); err != nil {
		t.Fatalf("approved command asked again: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { done <- approve(ctx, shellUsage(`ssh devbox "strata runtime stop"`)) }()
	if pending := waitUsagePending(t, &broker); pending.URL != "tcp://devbox/" {
		t.Fatalf("pending %+v", pending.Request)
	}
	cancel()
	<-done
	grants, _ := broker.Grants()
	for _, grant := range grants {
		if grant.Matches(webaccess.Request{URL: "tcp://devbox/", Reusable: true}) {
			t.Fatal("command grant approves plain web requests")
		}
	}
}

func TestUsageAsksOneLinkAtATimeAndDenyStops(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	done := make(chan error, 1)
	go func() {
		done <- broker.UsageApprover("chat")(context.Background(), shellUsage("curl https://a.example/x && ssh devbox uptime && curl https://b.example/y"))
	}()
	for _, want := range []string{"https://a.example/x", "https://b.example/y"} {
		pending := waitUsagePending(t, &broker)
		if pending.URL != want || len(broker.Pending("chat")) != 1 {
			t.Fatalf("want %s, pending %+v", want, pending.Request)
		}
		if err := broker.Decide("chat", pending.ID, "once", ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	pending := waitUsagePending(t, &broker)
	if pending.URL != "tcp://devbox/" {
		t.Fatalf("pending %+v", pending.Request)
	}
	if err := broker.Decide("chat", pending.ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("denied link allowed the command")
	}
}

func TestUsageAllowCommandIsBoundToExactCommandAndHost(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	approve := broker.UsageApprover("chat")
	req := shellUsage("echo approved")
	done := make(chan error, 1)
	go func() { done <- approve(context.Background(), req) }()
	pending := waitUsagePending(t, &broker)
	if err := broker.Decide("chat", pending.ID, "command-link", ""); err == nil {
		t.Fatal("command-link accepted without a link")
	}
	if err := broker.Decide("chat", pending.ID, "command", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := approve(context.Background(), req); err != nil {
		t.Fatalf("approved command asked again: %v", err)
	}
	for _, other := range []usage.Request{shellUsage("echo approved; rm -rf ~"), {Tool: "shell", Arguments: req.Arguments, Host: false}} {
		ctx, cancel := context.WithCancel(context.Background())
		go func() { done <- approve(ctx, other) }()
		waitUsagePending(t, &broker)
		cancel()
		<-done
	}
}

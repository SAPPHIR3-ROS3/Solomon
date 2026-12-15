package test

import (
	"context"
	"encoding/json"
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

func TestUsageWebCommandUsesNewLinkApproval(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	ctx := webaccess.WithPolicy(context.Background(), "ask-new-links", nil)
	approve := broker.UsageApprover("chat")
	req := usage.Request{Tool: "shell", Arguments: json.RawMessage(`{"command":"curl -s -H 'X: y' https://api.example.com/v1/items | jq ."}`), Host: true}
	done := make(chan error, 1)
	go func() { done <- approve(ctx, req) }()
	pending := waitUsagePending(t, &broker)
	if pending.Mode != "ask-new-links" || !pending.Reusable || pending.URL != "https://api.example.com/v1/items" {
		t.Fatalf("pending %+v", pending)
	}
	if err := broker.Decide("chat", pending.ID, "once", ""); err == nil {
		t.Fatal("once accepted for a new link")
	}
	if err := broker.Decide("chat", pending.ID, "link", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := approve(ctx, req); err != nil {
		t.Fatalf("granted link asked again: %v", err)
	}
	other := req
	other.Arguments = json.RawMessage(`{"command":"rm -rf ~; curl https://api.example.com/v1/items"}`)
	otherCtx, cancel := context.WithCancel(ctx)
	go func() { done <- approve(otherCtx, other) }()
	if pending := waitUsagePending(t, &broker); pending.URL != "https://api.example.com/v1/items" {
		t.Fatalf("pending %+v", pending)
	}
	cancel()
	<-done
	web := webaccess.Request{URL: "https://api.example.com/v1/items", Reusable: true}
	grants, _ := broker.Grants()
	for _, grant := range grants {
		if grant.Matches(web) {
			t.Fatal("command grant approves plain web requests")
		}
	}
}

func TestUsageWebCommandAsksOneLinkAtATime(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	ctx := webaccess.WithPolicy(context.Background(), "ask-new-links", nil)
	done := make(chan error, 1)
	go func() {
		done <- broker.UsageApprover("chat")(ctx, usage.Request{Tool: "shell", Arguments: json.RawMessage(`{"command":"curl https://a.example/x && ssh root@10.0.0.5 && curl https://b.example/y"}`), Host: true})
	}()
	for _, want := range []string{"https://a.example/x", "https://b.example/y", "tcp://10.0.0.5/"} {
		pending := waitUsagePending(t, &broker)
		if pending.URL != want || pending.Mode != "ask-new-links" || len(broker.Pending("chat")) != 1 {
			t.Fatalf("want %s, pending %+v", want, pending)
		}
		if err := broker.Decide("chat", pending.ID, "link", ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestUsageWebCommandDeniedLinkStopsCommand(t *testing.T) {
	t.Setenv("SOLOMON_HOME", t.TempDir())
	var broker webaccess.Broker
	ctx := webaccess.WithPolicy(context.Background(), "ask", nil)
	done := make(chan error, 1)
	go func() {
		done <- broker.UsageApprover("chat")(ctx, usage.Request{Tool: "shell", Arguments: json.RawMessage(`{"command":"curl https://a.example https://b.example"}`), Host: true})
	}()
	pending := waitUsagePending(t, &broker)
	if pending.Mode != "ask" || pending.URL != "https://a.example/" {
		t.Fatalf("pending %+v", pending)
	}
	if err := broker.Decide("chat", pending.ID, "deny", ""); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("denied link allowed the command")
	}
}

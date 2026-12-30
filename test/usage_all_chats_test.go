package test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func allChatsUsage(tool, args string) usage.Request {
	return usage.Request{Tool: tool, Arguments: json.RawMessage(args), AllChats: true}
}

func approvedWithoutAsking(t *testing.T, broker *webaccess.Broker, chat string, req usage.Request) bool {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	asked := false
	err := broker.UsageApproverWithPrompt(chat, func(context.Context, webaccess.Pending) (string, error) {
		asked = true
		return "deny", nil
	})(ctx, req)
	return err == nil && !asked
}

func TestAllChatsApprovalPersists(t *testing.T) {
	list := allChatsUsage("listChats", `{"allProjects":true,"intent":"List"}`)
	query := allChatsUsage("queryChats", `{"allProjects":true,"intent":"Count","limit":5,"sql":"SELECT 1"}`)
	for _, tc := range []struct {
		action            string
		sameChat, another bool
	}{{"once", false, false}, {"all-chats-here", true, false}, {"all-chats", true, true}} {
		t.Run(tc.action, func(t *testing.T) {
			t.Setenv("SOLOMON_HOME", t.TempDir())
			var broker webaccess.Broker
			done := make(chan error, 2)
			go func() { done <- broker.UsageApprover("chat")(t.Context(), query) }()
			pending := waitUsagePending(t, &broker)
			if pending.Summary != "Read the chats of all projects\nSELECT 1" || !pending.AllChats {
				t.Fatalf("pending = %+v", pending.Request)
			}
			if err := broker.Decide("chat", pending.ID, "command", ""); err == nil {
				t.Fatal("command grant accepted")
			}
			waiting := 1
			if tc.action != "once" {
				go func() { done <- broker.UsageApprover("chat")(t.Context(), list) }()
				waitPending(t, &broker, "chat", 2)
				waiting = 2
			}
			if err := broker.Decide("chat", pending.ID, tc.action, ""); err != nil {
				t.Fatal(err)
			}
			for range waiting {
				if err := <-done; err != nil {
					t.Fatal(err)
				}
			}
			var restarted webaccess.Broker
			if got := approvedWithoutAsking(t, &restarted, "chat", list); got != tc.sameChat {
				t.Errorf("same chat approved = %v", got)
			}
			if got := approvedWithoutAsking(t, &restarted, "other", query); got != tc.another {
				t.Errorf("other chat approved = %v", got)
			}
			if approvedWithoutAsking(t, &restarted, "chat", shellUsage("echo hi")) {
				t.Error("the grant approves shell commands")
			}
			if got := approvedWithoutAsking(t, &restarted, "chat", allChatsUsage("recall", `{"allProjects":true}`)); got != tc.sameChat {
				t.Errorf("recall approved = %v", got)
			}
			for _, tool := range []string{"update", "link", "forget"} {
				if approvedWithoutAsking(t, &restarted, "chat", allChatsUsage(tool, `{"allProjects":true}`)) {
					t.Errorf("the grant to read approves %s", tool)
				}
			}
			grants, err := restarted.Grants()
			if err != nil || (len(grants) == 1) != tc.another {
				t.Fatalf("grants = %+v, %v", grants, err)
			}
			for _, grant := range grants {
				if !strings.Contains(grant.Label(), "all projects") {
					t.Errorf("label = %q", grant.Label())
				}
				if err := restarted.Revoke(grant); err != nil {
					t.Fatal(err)
				}
			}
			if tc.another && approvedWithoutAsking(t, &restarted, "chat", list) {
				t.Error("still approved after revoking")
			}
		})
	}
}

func TestOtherGrantsDoNotOpenAllChats(t *testing.T) {
	request := webaccess.Request{AllChats: true, Reusable: true}
	for _, grant := range []webaccess.Grant{{}, {Command: "ls"}, {URL: "https://example.com/", Section: true}} {
		if grant.Matches(request) {
			t.Errorf("%+v opens every chat", grant)
		}
	}
	if (webaccess.Grant{AllChats: true}).Matches(webaccess.Request{URL: "https://example.com/", Reusable: true}) {
		t.Error("the chat grant opens the web")
	}
}

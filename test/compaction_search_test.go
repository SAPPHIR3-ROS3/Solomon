package test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestSearchCompaction(t *testing.T) {
	home := t.TempDir()
	setSolomonHome(t, home)
	savedReadChat(t, home, "project", "subchats", `{
		"id":"reference-chat",
		"messages":[{"role":"user","content":"mercury orbit current transcript"}],
		"uncompactedRaw":[
			{"compact_at":"2026-10-01T12:00:00Z","messages":[
				{"role":"assistant","content":"mercury discussion"},
				{"role":"user","content":"mercury transit"},
				{"role":"assistant","content":"mercury observation"},
				{"role":"user","content":"mercury telescope"},
				{"role":"assistant","content":"mercury sunlight"},
				{"role":"user","content":"mercury angle"},
				{"role":"tool","content":"mercury orbit tool output"}
			]},
			{"compact_at":"2026-10-02T12:00:00Z","messages":[
				{"role":"assistant","content":"---\n[Conversation summary]\n---\nmercury orbit summary"},
				{"role":"assistant","content":"<think>private reasoning</think>Mercury orbit"}
			]}
		]
	}`)
	for _, tc := range []struct {
		mode string
		env  *tools.Env
		args string
		want int
	}{
		{"agent", &tools.Env{ChatID: "reference-chat"}, `{"query":"mercury orbit","intent":"Find the earlier decision"}`, 5},
		{"chat", &tools.Env{}, `{"chatId":"reference-chat","query":"mercury orbit","intent":"Find the earlier decision"}`, 5},
		{"chat", &tools.Env{ChatID: "reference-chat"}, `{"query":"missing","intent":"Find the earlier decision"}`, 0},
	} {
		result, err := tools.Exec(t.Context(), tc.env, tc.mode, tooling.Invocation{Name: "searchCompaction", Args: json.RawMessage(tc.args)})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			ChatID  string `json:"chatId"`
			Matches []struct {
				Role    string `json:"role"`
				Index   int    `json:"index"`
				Content string `json:"content"`
			} `json:"matches"`
		}
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		if response.ChatID != "reference-chat" || response.Matches == nil || len(response.Matches) != tc.want {
			t.Fatalf("unexpected result: %s", raw)
		}
		if tc.want > 0 {
			top := response.Matches[0]
			if top.Content != "Mercury orbit" || top.Role != "assistant" || top.Index != 1 {
				t.Fatalf("unexpected top match: %+v", top)
			}
		}
		for _, excluded := range []string{"private reasoning", "current transcript", "tool output", "orbit summary"} {
			if strings.Contains(string(raw), excluded) {
				t.Fatalf("unexpected %q in %s", excluded, raw)
			}
		}
	}
}

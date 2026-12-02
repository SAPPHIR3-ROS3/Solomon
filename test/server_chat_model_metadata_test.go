package test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"
)

func TestMessageStatsPreserveRecordedTarget(t *testing.T) {
	server, stop := startServerForTest(t, serverruntime.Options{})
	defer stop()
	var created struct {
		Project struct{ ID string } `json:"project"`
	}
	decodeServerTestJSON(t, postJSONForServerTest(t, server.URL+"/__solomon/projects", map[string]string{"path": t.TempDir()}), &created)
	chatURL := server.URL + "/__solomon/projects/" + created.Project.ID + "/chats"
	var chat struct{ ID string }
	decodeServerTestJSON(t, postJSONForServerTest(t, chatURL, map[string]string{}), &chat)
	session, err := chatstore.ReadSession(created.Project.ID, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	session.Messages = []chatstore.Message{
		{Role: "assistant", Content: "hello", Provider: "custom-provider", Model: "recorded-model"},
		{Role: "assistant", Content: "legacy answer", ResponseTokens: 5},
		{Role: "assistant", Content: "reported zero", ResponseTokens: 1, CacheUsageTracked: true},
		{Role: "assistant", Provider: "Cursor Sub", Model: "cursor-grok-4.7", PromptTokens: 658104, CachedPromptTokens: 560000},
		{Role: "assistant", Provider: "Cursor Sub", Model: "cursor-grok-4.7", PromptTokens: 658104, PromptContextEstimate: 20000},
	}
	if err := chatstore.WriteSession(created.Project.ID, session); err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(chatURL + "/" + chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var opened struct {
		Messages []struct {
			Stats *struct {
				ContextTokens             int64  `json:"contextTokens"`
				ContextEstimated          bool   `json:"contextEstimated"`
				TotalTokens               int64  `json:"totalTokens"`
				Provider                  string `json:"provider"`
				Model                     string `json:"model"`
				ResponseTokens            int64  `json:"responseTokens"`
				CachedPromptTokens        int64  `json:"cachedPromptTokens"`
				CacheCreationPromptTokens int64  `json:"cacheCreationPromptTokens"`
			} `json:"stats"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(response.Body).Decode(&opened); err != nil {
		t.Fatal(err)
	}
	if len(opened.Messages) != 5 || opened.Messages[0].Stats == nil || opened.Messages[1].Stats == nil {
		t.Fatalf("missing message statistics: %+v", opened.Messages)
	}
	stats := opened.Messages[0].Stats
	if stats.Provider != "custom-provider" || stats.Model != "recorded-model" {
		t.Fatalf("stats lost recorded target: %+v", stats)
	}
	legacy := opened.Messages[1].Stats
	if legacy.Provider != "" || legacy.Model != "" || legacy.ResponseTokens != 5 {
		t.Fatalf("legacy stats: %+v", legacy)
	}
	if legacy.CachedPromptTokens != -1 || legacy.CacheCreationPromptTokens != -1 {
		t.Fatalf("legacy cache must be unknown: %+v", legacy)
	}
	zero := opened.Messages[2].Stats
	if zero == nil || zero.CachedPromptTokens != 0 || zero.CacheCreationPromptTokens != 0 {
		t.Fatalf("reported zero lost: %+v", zero)
	}
	cursor := opened.Messages[3].Stats
	if cursor == nil || !cursor.ContextEstimated || cursor.ContextTokens <= 0 || cursor.ContextTokens >= 1000 || cursor.CachedPromptTokens != -1 || cursor.TotalTokens != cursor.ContextTokens {
		t.Fatalf("legacy Cursor stats: %+v", cursor)
	}
	cursor = opened.Messages[4].Stats
	if cursor == nil || !cursor.ContextEstimated || cursor.ContextTokens != 20000 || cursor.TotalTokens != 20000 {
		t.Fatalf("recorded Cursor stats: %+v", cursor)
	}
}

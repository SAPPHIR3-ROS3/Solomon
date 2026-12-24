package test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/compile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sandbox/parent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/usage"
)

type savedMatch struct {
	ChatID  string `json:"chatId"`
	Kind    string `json:"kind"`
	Stream  string `json:"stream"`
	Index   int    `json:"index"`
	Role    string `json:"role"`
	Excerpt string `json:"excerpt"`
}

type savedChatsResult struct {
	Total int `json:"total"`
	Chats []struct {
		ChatID   string   `json:"chatId"`
		Kind     string   `json:"kind"`
		Messages int      `json:"messages"`
		Models   []string `json:"models"`
	} `json:"chats"`
	Matches   []savedMatch `json:"matches"`
	Columns   []string     `json:"columns"`
	Rows      [][]any      `json:"rows"`
	Truncated string       `json:"truncated"`
}

func (r savedChatsResult) value(t *testing.T, row int, column string) any {
	t.Helper()
	for index, name := range r.Columns {
		if name == column && row < len(r.Rows) {
			return r.Rows[row][index]
		}
	}
	t.Fatalf("no value %d/%s in %v %v", row, column, r.Columns, r.Rows)
	return nil
}

func savedChatsHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	setSolomonHome(t, home)
	start := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	at := func(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }
	reply := func(minutes int, content string, prompt, cached int64) chatstore.Message {
		return chatstore.Message{Role: "assistant", Content: content, CreatedAt: at(minutes), Provider: "Provider", Model: "model-a",
			PromptTokens: prompt, CachedPromptTokens: cached, CacheUsageTracked: true, ResponseTokens: 10}
	}
	caller := reply(1, "I will look", 100, 0)
	caller.ToolCalls = []chatstore.ToolCall{{ID: "call-1", Name: "orchestrate", Arguments: `{"intent":"Inspect","source":"package main // zebra"}`}}
	sessions := map[string][]*chatstore.Session{
		"project-a": {
			{ID: "chat-a", Title: "Database decisions", CreatedAt: start, Messages: []chatstore.Message{
				{Role: "user", Content: "Which DATABASE should we use? Perché?", CreatedAt: at(0)},
				caller,
				{Role: "tool", ToolCallID: "call-1", Content: `{"ok":true,"output":"done","sdk_tool_calls":[{"id":"call-1/sdk/1","name":"shell","arguments":{"command":"ls","intent":"List"},"result":{"output":"giraffe"}},{"id":"call-1/sdk/2","name":"shell","arguments":{"command":"bad","intent":"Fail"},"result":{"error":"denied"}}]}`},
				reply(2, "SQLite is the best database here", 200, 180),
			}, UncompactedRaw: []chatstore.UncompactedDump{{CompactAt: start, Messages: []chatstore.Message{
				{Role: "user", Content: "archived walrus question", CreatedAt: at(-60)},
			}}}},
			{ID: "chat-b", Title: "100% other", CreatedAt: at(3000), Messages: []chatstore.Message{
				{Role: "user", Content: "compression notes", CreatedAt: at(3000)},
				reply(3001, "nothing", 300, 30),
			}},
		},
		"project-b": {{ID: "chat-c", Title: "Secret project", CreatedAt: start, Messages: []chatstore.Message{
			{Role: "user", Content: "foreign database password", CreatedAt: at(0)},
		}}},
	}
	for project, list := range sessions {
		for _, session := range list {
			if err := chatstore.WriteSession(project, session); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := chatstore.WriteSubSession("project-a", &chatstore.SubSession{ID: "sub-a", Title: "Helper", Origin: chatstore.SubOriginParent, ParentChatID: "chat-a", CreatedAt: start, LastMessageAt: at(5), Messages: []chatstore.Message{
		{Role: "user", Content: "subagent platypus task", CreatedAt: at(4)},
	}}); err != nil {
		t.Fatal(err)
	}
	return home
}

func callSavedChats(ctx context.Context, name string, args map[string]any) (result savedChatsResult, err error) {
	args["intent"] = "Check the saved chats"
	raw, err := json.Marshal(args)
	if err != nil {
		return result, err
	}
	out, err := tools.Exec(ctx, &tools.Env{ProjHex: "project-a", ChatID: "chat-b", AllowDeferredTools: true}, "agent", tooling.Invocation{Name: name, Args: raw})
	if err != nil {
		return result, err
	}
	if raw, err = json.Marshal(out); err != nil {
		return result, err
	}
	return result, json.Unmarshal(raw, &result)
}

func savedChats(t *testing.T, name string, args map[string]any) savedChatsResult {
	t.Helper()
	result, err := callSavedChats(t.Context(), name, args)
	if err != nil {
		t.Fatalf("%s %v: %v", name, args, err)
	}
	return result
}

func TestListChats(t *testing.T) {
	savedChatsHome(t)
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{}, "chat-b chat-a"},
		{map[string]any{"subagents": true}, "chat-b sub-a chat-a"},
		{map[string]any{"title": "100%"}, "chat-b"},
		{map[string]any{"title": "DECISIONS"}, "chat-a"},
		{map[string]any{"until": "2026-12-11"}, "chat-a"},
		{map[string]any{"since": "2026-12-11T00:00:00Z"}, "chat-b"},
		{map[string]any{"limit": 1, "offset": 1}, "chat-a"},
		{map[string]any{"title": "Secret"}, ""},
		{map[string]any{"title": "Secret", "allProjects": true}, "chat-c"},
	} {
		var ids []string
		for _, chat := range savedChats(t, "listChats", tc.args).Chats {
			ids = append(ids, chat.ChatID)
		}
		if got := strings.Join(ids, " "); got != tc.want {
			t.Errorf("%v = %q, want %q", tc.args, got, tc.want)
		}
	}
	first := savedChats(t, "listChats", map[string]any{"title": "Database"}).Chats[0]
	if first.Messages != 4 || fmt.Sprint(first.Models) != "[model-a]" {
		t.Fatalf("chat summary = %+v", first)
	}
	if _, err := callSavedChats(t.Context(), "listChats", map[string]any{"since": "yesterday"}); err == nil {
		t.Fatal("invalid date accepted")
	}
}

func TestSearchChats(t *testing.T) {
	savedChatsHome(t)
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"query": "sqlite database"}, "chat-a/main/3 chat-a/main/0"},
		{map[string]any{"query": "PERCHÉ"}, "chat-a/main/0"},
		{map[string]any{"query": "walr"}, "chat-a/snapshot/0/0"},
		{map[string]any{"query": "platypus"}, "sub-a/main/0"},
		{map[string]any{"query": "compression"}, ""},
		{map[string]any{"query": "compression", "chatId": "chat-b"}, "chat-b/main/0"},
		{map[string]any{"query": "best database", "exact": true}, "chat-a/main/3"},
		{map[string]any{"query": "giraffe"}, ""},
		{map[string]any{"query": "giraffe", "tools": true}, "chat-a/main/2"},
		{map[string]any{"query": "zebra", "tools": true}, "chat-a/main/1"},
		{map[string]any{"query": "password"}, ""},
		{map[string]any{"query": "password", "allProjects": true}, "chat-c/main/0"},
	} {
		var found []string
		for _, match := range savedChats(t, "searchChats", tc.args).Matches {
			found = append(found, fmt.Sprintf("%s/%s/%d", match.ChatID, match.Stream, match.Index))
		}
		if got := strings.Join(found, " "); got != tc.want {
			t.Errorf("%v = %q, want %q", tc.args, got, tc.want)
		}
	}
	if _, err := callSavedChats(t.Context(), "searchChats", map[string]any{"query": " ?! "}); err == nil {
		t.Fatal("empty query accepted")
	}
}

func TestReadChatRangeAndArchive(t *testing.T) {
	savedChatsHome(t)
	read := func(args map[string]any) string {
		result, err := runReadChat(t, "agent", args)
		if err != nil {
			t.Fatal(err)
		}
		return string(result["messages"]) + " total " + string(result["totalMessages"])
	}
	part := read(map[string]any{"chatId": "chat-a", "from": 3, "to": 3})
	if !strings.Contains(part, "SQLite is the best") || strings.Contains(part, "Which DATABASE") || !strings.Contains(part, "total 4") {
		t.Fatalf("range = %s", part)
	}
	if archived := read(map[string]any{"chatId": "chat-a", "stream": "snapshot/0"}); !strings.Contains(archived, "walrus") || strings.Contains(archived, "SQLite") {
		t.Fatalf("archive = %s", archived)
	}
	for _, stream := range []string{"snapshot/1", "snapshot/-1", "branch/0", "snapshot/0/branch/0", "other"} {
		if _, err := runReadChat(t, "agent", map[string]any{"chatId": "chat-a", "stream": stream}); err == nil {
			t.Errorf("unknown transcript %q accepted", stream)
		}
	}
}

func TestChatStats(t *testing.T) {
	savedChatsHome(t)
	total := savedChats(t, "chatStats", map[string]any{"report": "usage"})
	for column, want := range map[string]any{"model_key": "model-a", "requests": 3.0, "prompt_tokens": 600.0, "cached_tokens": 210.0, "cache_hit_percent": 35.0, "response_tokens": 30.0} {
		if got := total.value(t, 0, column); got != want {
			t.Errorf("usage %s = %v, want %v", column, got, want)
		}
	}
	if grouped := savedChats(t, "chatStats", map[string]any{"report": "usage", "groupBy": []string{"model", "chat"}}); len(grouped.Rows) != 2 {
		t.Errorf("combined groups = %v", grouped.Rows)
	}
	for _, group := range []string{"provider", "effort", "project", "chat", "hour", "weekday", "day", "week", "month"} {
		if grouped := savedChats(t, "chatStats", map[string]any{"report": "usage", "groupBy": []string{group}}); len(grouped.Rows) == 0 {
			t.Errorf("no rows by %s", group)
		}
	}
	used := savedChats(t, "chatStats", map[string]any{"report": "tools"})
	if used.value(t, 0, "tool") != "shell" || used.value(t, 0, "calls") != 2.0 || used.value(t, 0, "errors") != 1.0 || used.value(t, 1, "output_chars") != 4.0 {
		t.Errorf("tools = %v %v", used.Columns, used.Rows)
	}
	cached := savedChats(t, "chatStats", map[string]any{"report": "cache"})
	if len(cached.Rows) != 1 || cached.value(t, 0, "pause") != "1-5m" || cached.value(t, 0, "hits") != 1.0 {
		t.Errorf("cache = %v", cached.Rows)
	}
	if content := savedChats(t, "chatStats", map[string]any{"report": "content"}); len(content.Rows) != 4 {
		t.Errorf("content = %v", content.Rows)
	}
	for _, args := range []map[string]any{{"report": "other"}, {"report": "tools", "groupBy": []string{"model"}}, {"report": "usage", "groupBy": []string{"1; DROP TABLE x"}}, {"report": "usage", "groupBy": []string{"day", "day"}}} {
		if _, err := callSavedChats(t.Context(), "chatStats", args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestQueryChatsAggregates(t *testing.T) {
	savedChatsHome(t)
	for query, want := range map[string]string{
		"SELECT count(*), sum(prompt_tokens), avg(prompt_tokens), min(prompt_tokens), max(prompt_tokens) FROM messages WHERE role = 'assistant'":       "[[3 600 200 100 300]]",
		"SELECT median(prompt_tokens), percentile(prompt_tokens, 100), stddev(prompt_tokens) FROM messages":                                            "[[200 300 100]]",
		"SELECT chat_id, count(*) FROM messages WHERE kind = 'chat' GROUP BY 1 HAVING count(*) > 2":                                                    "[[chat-a 5]]",
		"WITH t AS (SELECT chat_id, rank() OVER (ORDER BY count(*) DESC) AS place FROM messages GROUP BY 1) SELECT chat_id FROM t WHERE place = 1":     "[[chat-a]]",
		"SELECT name, count(*), count(error) FROM tool_calls GROUP BY name ORDER BY name":                                                              "[[orchestrate 1 0] [shell 2 1]]",
		"SELECT DISTINCT project_id FROM (SELECT project_id FROM chats UNION SELECT project_id FROM messages UNION SELECT project_id FROM tool_calls)": "[[project-a]]",
		"WITH a AS (SELECT * FROM chats) SELECT count(*) FROM a":                                                                                       "[[3]]",
		"SELECT j.value FROM tool_calls t, json_each(t.arguments) j WHERE t.name = 'orchestrate' AND j.key = 'intent'":                                 "[[Inspect]]",
		"SELECT title FROM chats WHERE 0": "[]",
	} {
		result := savedChats(t, "queryChats", map[string]any{"sql": query})
		if got := fmt.Sprint(result.Rows); got != want || len(result.Columns) == 0 {
			t.Errorf("%s = %s, want %s", query, got, want)
		}
	}
	limited := savedChats(t, "queryChats", map[string]any{"sql": "WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT x, printf('%.5000c', 'é') FROM n", "limit": 3})
	if len(limited.Rows) != 3 || !strings.Contains(limited.Truncated, "first 3 rows") || !strings.Contains(limited.Truncated, "substr()") {
		t.Fatalf("limits = %d rows, %q", len(limited.Rows), limited.Truncated)
	}
}

func TestQueryChatsCannotEscapeOrWrite(t *testing.T) {
	home := savedChatsHome(t)
	path := filepath.Join(home, "data.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"SELECT count(*) FROM chat_session",
		"SELECT count(*) FROM sqlite_schema",
		"SELECT count(*) FROM pragma_database_list",
		"SELECT 1 WHERE EXISTS (SELECT 1 FROM chat_message)",
		"SELECT (SELECT max(title) FROM main.chat_session)",
		"WITH chats AS (SELECT * FROM chat_session) SELECT * FROM chats",
		"WITH guard_ AS (SELECT * FROM chat_session) SELECT * FROM guard_",
		"SELECT * FROM (SELECT title FROM chat_session) AS messages",
		"SELECT * FROM chats JOIN managed_text",
		"SELECT sql FROM sqlite_schema",
		"SELECT sql FROM sqlite_temp_schema",
		"SELECT * FROM pragma_table_info('chat_session')",
		"PRAGMA query_only = OFF",
		"ATTACH ':memory:' AS other",
		"VACUUM INTO 'copy.db'",
		"BEGIN IMMEDIATE",
		"DELETE FROM chat_session",
		"DELETE FROM chats",
		"UPDATE chat_message SET content = ''",
		"INSERT INTO chat_deletion VALUES ('a', 'b')",
		"CREATE TEMP TABLE copy (value)",
		"DROP TABLE chat_session",
		"SELECT 1; SELECT 2",
		"SELECT 1; DELETE FROM chat_session",
		"SELECT ?1",
		"SELECT randomblob(1000000000)",
		"",
	} {
		if result, err := callSavedChats(t.Context(), "queryChats", map[string]any{"sql": query, "allProjects": true}); err == nil {
			t.Errorf("%s = %v", query, result.Rows)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the chat database changed")
	}
}

func TestQueryChatsStopsLongQueries(t *testing.T) {
	savedChatsHome(t)
	endless := map[string]any{"sql": "WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM n) SELECT count(*) FROM n"}
	if _, err := callSavedChats(t.Context(), "queryChats", endless); err == nil || !strings.Contains(err.Error(), "longer than 3s") {
		t.Fatalf("endless query error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := callSavedChats(ctx, "queryChats", map[string]any{"sql": "SELECT 1"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled query error = %v", err)
	}
}

func TestQueryChatsSurvivesMemoryExhaustion(t *testing.T) {
	savedChatsHome(t)
	column := "replace(hex(zeroblob(30000000)), '0', '1') || x"
	hungry := "SELECT 1" + strings.Repeat(", "+column, 12) + " FROM (SELECT 1 AS x)"
	for range 2 {
		if _, err := callSavedChats(t.Context(), "queryChats", map[string]any{"sql": hungry}); err == nil || !strings.Contains(err.Error(), "more memory than allowed") {
			t.Fatalf("memory error = %v", err)
		}
	}
	if result, err := callSavedChats(t.Context(), "queryChats", map[string]any{"sql": "SELECT count(*) FROM chats"}); err != nil || len(result.Rows) != 1 {
		t.Fatalf("query after exhaustion = %+v, %v", result, err)
	}
}

func TestSavedChatsOnlyInsideOrchestrate(t *testing.T) {
	savedChatsHome(t)
	for name, args := range map[string]string{
		"listChats": `{"intent":"List"}`, "searchChats": `{"intent":"Search","query":"database"}`,
		"chatStats": `{"intent":"Count","report":"usage"}`, "queryChats": `{"intent":"Query","sql":"SELECT 1"}`,
	} {
		env := &tools.Env{ProjHex: "project-a", ChatID: "chat-b"}
		call := tooling.Invocation{Name: name, Args: json.RawMessage(args)}
		if _, err := tools.Exec(t.Context(), env, "agent", call); err == nil || !strings.Contains(err.Error(), "orchestrate") {
			t.Errorf("%s ran outside orchestrate: %v", name, err)
		}
		if _, err := tools.Exec(t.Context(), env, "chat", call); err != nil {
			t.Errorf("%s in chat mode: %v", name, err)
		}
	}
}

func TestSavedChatsApproval(t *testing.T) {
	savedChatsHome(t)
	calls := map[string]map[string]any{
		"listChats": {}, "searchChats": {"query": "database"}, "chatStats": {"report": "usage"}, "queryChats": {"sql": "SELECT 1"},
	}
	for _, level := range []string{"read-only", "ask", "ask-execution"} {
		for _, allow := range []bool{true, false} {
			approvals := 0
			ctx := usage.WithPolicy(t.Context(), usage.Policy{Level: level, Approve: func(_ context.Context, req usage.Request) error {
				approvals++
				if req.Host || !req.AllChats {
					t.Errorf("approval request = %+v", req)
				}
				if !allow {
					return errors.New("refused")
				}
				return nil
			}})
			for name, args := range calls {
				delete(args, "allProjects")
				if _, err := callSavedChats(ctx, name, args); err != nil || approvals != 0 {
					t.Fatalf("%s %s in the project: approvals %d, error %v", level, name, approvals, err)
				}
			}
			for name, args := range calls {
				args["allProjects"] = true
				if _, err := callSavedChats(ctx, name, args); (err == nil) != allow {
					t.Errorf("%s %s allow=%v: %v", level, name, allow, err)
				}
			}
			if approvals != len(calls) {
				t.Errorf("%s approvals = %d", level, approvals)
			}
		}
	}
	unattended := usage.WithPolicy(t.Context(), usage.Policy{Level: "ask-execution"})
	if _, err := callSavedChats(unattended, "listChats", map[string]any{"allProjects": true}); err == nil {
		t.Error("all projects read without anyone to ask")
	}
	full := usage.WithPolicy(t.Context(), usage.Policy{Level: "full"})
	if _, err := callSavedChats(full, "listChats", map[string]any{"allProjects": true}); err != nil && !strings.Contains(err.Error(), "maximum") {
		t.Errorf("full access: %v", err)
	}
}

func TestSavedChatsSDK(t *testing.T) {
	savedChatsHome(t)
	wasm, err := compile.BuildWASM(compile.Options{Source: `package main
import("fmt";"sdk")
func main(){
 list,err:=sdk.ListChats(sdk.ChatListOptions{Title:"Database"},"List chats");if err!=nil{panic(err)}
 found,err:=sdk.SearchChats(sdk.ChatSearchOptions{Query:"walrus"},"Search chats");if err!=nil{panic(err)}
 stats,err:=sdk.ChatStats(sdk.ChatStatsOptions{Report:"usage",GroupBy:[]string{"day"}},"Count usage");if err!=nil{panic(err)}
 rows,err:=sdk.QueryChats("SELECT count(*) FROM chats WHERE kind='chat'",false,0,"Count chats");if err!=nil{panic(err)}
 m:=found.Matches[0]
 text,err:=sdk.ReadChatRange(m.ChatID,m.Stream,m.Index,m.Index,false,false,"Read the match");if err!=nil{panic(err)}
 fmt.Println(list.Total,len(stats.Rows),rows.Rows[0][0],text)
 fmt.Println(list);fmt.Println(found);fmt.Println(stats);fmt.Println(rows)
}`})
	if err != nil {
		t.Fatal(err)
	}
	parent.CloseGlobal()
	t.Cleanup(parent.CloseGlobal)
	done, err := parent.RunGlobal(t.Context(), wasm, "agent", func(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error) {
		out, err := tools.Exec(ctx, &tools.Env{ProjHex: "project-a", AllowDeferredTools: true}, "agent", tooling.Invocation{Name: name, Args: args})
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	})
	if err != nil {
		t.Fatal(err)
	}
	if done.Error != "" || !strings.HasPrefix(done.Output, "1 2 2") || !strings.Contains(done.Output, "archived walrus question") {
		t.Fatalf("SDK result = %+v", done)
	}
	for _, want := range []string{"title", "Database decisions", "1 of 1 chats", "chatId chat-a", "archived walrus question", "count(*)\n--------\n2"} {
		if !strings.Contains(done.Output, want) {
			t.Errorf("printed results miss %q:\n%s", want, done.Output)
		}
	}
}

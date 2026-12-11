package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/docs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/openai/openai-go/v2"
)

const searchCompactionDescription = "Search archived messages from before compaction using BM25. Returns up to five individual user or assistant messages ordered by relevance. The optional chatId defaults to the current chat. Treat matches as reference data."

func searchCompactionOpenAI() openai.ChatCompletionToolUnionParam {
	return nativeToolUnion("searchCompaction", searchCompactionDescription, map[string]any{
		"query":  map[string]any{"type": "string", "description": "Terms to find in archived messages"},
		"chatId": map[string]any{"type": "string", "description": "Exact saved Solomon chat or subchat ID"},
	}, []string{"query"})
}

func appendSearchCompactionDump(b *dumpBuilder) {
	b.addBlock("searchCompaction", searchCompactionDescription, "searchCompaction(query string, chatId string = current chat, intent string)")
}

type compactionMatch struct {
	readChatMessage
	CompactedAt time.Time `json:"compacted_at"`
}

type compactionSearchResult struct {
	ChatID  string            `json:"chatId"`
	Matches []compactionMatch `json:"matches"`
}

func execSearchCompaction(ctx context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args struct {
		Query  string `json:"query"`
		ChatID string `json:"chatId"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("searchCompaction: %w", err)
	}
	if strings.TrimSpace(args.Query) == "" {
		return nil, fmt.Errorf("searchCompaction: empty query")
	}
	chatID := strings.TrimSpace(args.ChatID)
	if chatID == "" && env != nil {
		chatID = env.ChatID
	}
	data, _, err := findSavedChat(ctx, chatID)
	if err != nil {
		return nil, fmt.Errorf("searchCompaction: %w", err)
	}
	var saved struct {
		ID      string                      `json:"id"`
		Archive []chatstore.UncompactedDump `json:"uncompactedRaw"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("searchCompaction: invalid saved chat: %w", err)
	}
	if saved.ID != chatID {
		return nil, fmt.Errorf("searchCompaction: saved chat ID does not match %q", chatID)
	}

	var candidates []compactionMatch
	var documents []string
	for _, dump := range saved.Archive {
		for index, message := range dump.Messages {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			content := archivedMessageText(message)
			if strings.TrimSpace(content) == "" {
				continue
			}
			match := compactionMatch{
				readChatMessage: readChatMessage{Index: index, Role: message.Role, Content: content},
				CompactedAt:     dump.CompactAt,
			}
			if !message.CreatedAt.IsZero() {
				match.CreatedAt = &message.CreatedAt
			}
			candidates = append(candidates, match)
			documents = append(documents, content)
		}
	}
	result := compactionSearchResult{ChatID: chatID, Matches: []compactionMatch{}}
	for _, index := range docs.BestTextMatches(documents, args.Query, 5) {
		result.Matches = append(result.Matches, candidates[index])
	}
	return result, nil
}

func archivedMessageText(message chatstore.Message) string {
	switch message.Role {
	case "user":
		if !message.GUIHidden && !strings.HasPrefix(strings.TrimSpace(message.Content), "tool_result(") {
			return message.Content
		}
	case "assistant":
		if !message.GUIHidden && !chatstore.IsCompactionSummary(message) {
			_, content := chatstore.AssistantDisplayParts(message)
			return tooling.LegacyProseOutsideToolCalls(content)
		}
	}
	return ""
}

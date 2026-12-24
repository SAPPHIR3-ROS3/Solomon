package chatquery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/bm25"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"github.com/ncruces/go-sqlite3"
)

const (
	maximumTerms      = 20
	maximumCandidates = 20000
	maximumToolRows   = 2000
	toolWindow        = 4000
	excerptBefore     = 120
	excerptLength     = 500
)

type SearchOptions struct {
	Filter
	Text        string
	Exact       bool
	Tools       bool
	Limit       int
	CurrentChat string
}

type Match struct {
	ChatID      string `json:"chatId"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	ProjectID   string `json:"projectId"`
	ProjectRoot string `json:"projectRoot,omitempty"`
	Stream      string `json:"stream"`
	Index       int    `json:"index"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at,omitempty"`
	Excerpt     string `json:"excerpt"`
	messageID   string
	text        string
}

type SearchResult struct {
	Total      int     `json:"total"`
	Incomplete string  `json:"incomplete,omitempty"`
	Matches    []Match `json:"matches"`
}

func Search(ctx context.Context, scope Scope, options SearchOptions) (*SearchResult, error) {
	text := strings.TrimSpace(options.Text)
	terms := []string{text}
	if !options.Exact {
		terms = bm25.Tokenize(text)
		slices.Sort(terms)
		terms = slices.Compact(terms)
	}
	if text == "" || len(terms) == 0 {
		return nil, errors.New("empty query")
	}
	if len(terms) > maximumTerms {
		return nil, fmt.Errorf("the query has %d different words; use at most %d", len(terms), maximumTerms)
	}
	return read(ctx, scope, func(r *reader) (*SearchResult, error) {
		result := &SearchResult{Matches: []Match{}}
		candidates, err := r.candidates(options, terms, result)
		if err != nil {
			return nil, err
		}
		ranked := rank(candidates, terms, options.Exact)
		result.Total = len(ranked)
		ranked = ranked[:min(len(ranked), clamp(options.Limit, 10, 50))]
		for _, match := range ranked {
			match.Excerpt = excerpt(match.text, terms)
			err := r.each("SELECT title, project_root FROM chats WHERE project_id = :project AND chat_id = :chat LIMIT 1",
				map[string]any{"project": match.ProjectID, "chat": match.ChatID}, func(s *sqlite3.Stmt) (bool, error) {
					match.Title, match.ProjectRoot = s.ColumnText(0), s.ColumnText(1)
					return true, nil
				})
			if err != nil {
				return nil, err
			}
			result.Matches = append(result.Matches, match)
		}
		return result, nil
	})
}

func (r *reader) candidates(options SearchOptions, terms []string, result *SearchResult) ([]Match, error) {
	conditions, arguments, err := options.conditions("created_at")
	if err != nil {
		return nil, err
	}
	if options.CurrentChat != "" && strings.TrimSpace(options.ChatID) == "" {
		conditions += " AND NOT (chat_id = :current AND stream = 'main')"
		arguments["current"] = options.CurrentChat
	}
	for index, term := range terms {
		arguments[fmt.Sprintf("term%d", index)] = likePattern(term)
	}
	var matches []Match
	seen := map[string]bool{}
	gather := func(query string, limit int, clean bool) error {
		count := 0
		arguments["limit"] = limit
		err := r.each(query, arguments, func(s *sqlite3.Stmt) (bool, error) {
			count++
			match := Match{
				ProjectID: s.ColumnText(0), ChatID: s.ColumnText(1), Kind: s.ColumnText(2), Stream: s.ColumnText(3), Index: s.ColumnInt(4),
				messageID: s.ColumnText(5), Role: s.ColumnText(6), CreatedAt: s.ColumnText(7), text: s.ColumnText(8),
			}
			key := match.ProjectID + "/" + match.messageID + "/" + match.Role
			if clean {
				match.text = MessageText(chatstore.Message{Role: match.Role, Content: match.text})
			} else if match.Role != "tool" {
				key += "/" + s.ColumnText(9)
			}
			if strings.TrimSpace(match.text) != "" && !seen[key] {
				seen[key] = true
				matches = append(matches, match)
			}
			return true, nil
		})
		if count == limit {
			result.Incomplete = "too many candidates: only the most recent ones were ranked; add words, a chat or a date range"
		}
		return err
	}
	const columns = "SELECT project_id, chat_id, kind, stream, position, message_id, "
	const newest = " ORDER BY created_at DESC LIMIT :limit"
	err = gather(columns+"role, created_at, content FROM messages WHERE role IN ('user', 'assistant') AND NOT hidden AND ("+
		likeTerms("content", terms, " OR ")+")"+conditions+newest, maximumCandidates, true)
	if err != nil || !options.Tools {
		return matches, err
	}
	err = gather(columns+"role, created_at, "+window("content", terms)+" FROM messages WHERE role = 'tool' AND "+
		likeTerms("content", terms, " AND ")+conditions+newest, maximumToolRows, false)
	if err != nil {
		return nil, err
	}
	err = gather(columns+"'tool_call', created_at, "+window("arguments", terms)+", tool_call_id FROM tool_calls WHERE parent_tool IS NULL AND "+
		likeTerms("arguments", terms, " AND ")+conditions+newest, maximumToolRows, false)
	return matches, err
}

func likeTerms(column string, terms []string, separator string) string {
	conditions := make([]string, len(terms))
	for index := range terms {
		conditions[index] = fmt.Sprintf(`%s LIKE :term%d ESCAPE '\'`, column, index)
	}
	return strings.Join(conditions, separator)
}

func window(column string, terms []string) string {
	longest := slices.MaxFunc(terms, func(a, b string) int { return cmp.Compare(len(a), len(b)) })
	return fmt.Sprintf("substr(%s, max(1, instr(lower(%s), lower(%s)) - %d), %d)", column, column, sqlite3.Quote(longest), toolWindow/4, toolWindow)
}

func rank(candidates []Match, terms []string, exact bool) []Match {
	slices.SortStableFunc(candidates, func(a, b Match) int { return cmp.Compare(b.CreatedAt, a.CreatedAt) })
	if exact {
		needle := strings.ToLower(terms[0])
		return slices.DeleteFunc(candidates, func(match Match) bool { return !strings.Contains(strings.ToLower(match.text), needle) })
	}
	documents := make([]string, len(candidates))
	for index, match := range candidates {
		documents[index] = match.text
	}
	var ranked []Match
	used := make([]bool, len(candidates))
	for _, entry := range bm25.New(documents).Ranked(terms) {
		used[entry.Index] = true
		ranked = append(ranked, candidates[entry.Index])
	}
	for index, match := range candidates {
		lower := strings.ToLower(match.text)
		if !used[index] && !slices.ContainsFunc(terms, func(term string) bool { return !strings.Contains(lower, term) }) {
			ranked = append(ranked, match)
		}
	}
	return ranked
}

func excerpt(text string, terms []string) string {
	runes := []rune(text)
	lower := make([]rune, len(runes))
	for index, char := range runes {
		lower[index] = unicode.ToLower(char)
	}
	start := len(runes)
	for _, term := range terms {
		if before, _, found := strings.Cut(string(lower), strings.ToLower(term)); found {
			start = min(start, len([]rune(before)))
		}
	}
	if start == len(runes) {
		start = 0
	}
	start = max(0, start-excerptBefore)
	end := min(len(runes), start+excerptLength)
	result := string(runes[start:end])
	if start > 0 {
		result = "…" + result
	}
	if end < len(runes) {
		result += "…"
	}
	return result
}

func MessageText(message chatstore.Message) string {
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

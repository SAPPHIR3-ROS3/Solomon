package sdk

import (
	"encoding/json"
	"fmt"
	"strings"
)

type ChatListOptions struct {
	Title       string `json:"title,omitempty"`
	Since       string `json:"since,omitempty"`
	Until       string `json:"until,omitempty"`
	Subagents   bool   `json:"subagents,omitempty"`
	AllProjects bool   `json:"allProjects,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Offset      int    `json:"offset,omitempty"`
}

type SavedChat struct {
	ChatID       string   `json:"chatId"`
	Title        string   `json:"title"`
	Kind         string   `json:"kind"`
	ParentChatID string   `json:"parentChatId"`
	ProjectID    string   `json:"projectId"`
	ProjectRoot  string   `json:"projectRoot"`
	CreatedAt    string   `json:"created_at"`
	LastActivity string   `json:"last_activity"`
	Messages     int      `json:"messages"`
	Models       []string `json:"models"`
}

type ChatList struct {
	Total int         `json:"total"`
	Chats []SavedChat `json:"chats"`
}

type ChatSearchOptions struct {
	Query       string `json:"query"`
	Exact       bool   `json:"exact,omitempty"`
	Tools       bool   `json:"tools,omitempty"`
	ChatID      string `json:"chatId,omitempty"`
	Since       string `json:"since,omitempty"`
	Until       string `json:"until,omitempty"`
	AllProjects bool   `json:"allProjects,omitempty"`
	Limit       int    `json:"limit,omitempty"`
}

type ChatMatch struct {
	ChatID      string `json:"chatId"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	ProjectID   string `json:"projectId"`
	ProjectRoot string `json:"projectRoot"`
	Stream      string `json:"stream"`
	Index       int    `json:"index"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at"`
	Excerpt     string `json:"excerpt"`
}

type ChatMatches struct {
	Total      int         `json:"total"`
	Incomplete string      `json:"incomplete"`
	Matches    []ChatMatch `json:"matches"`
}

type ChatStatsOptions struct {
	Report      string   `json:"report"`
	GroupBy     []string `json:"groupBy,omitempty"`
	ChatID      string   `json:"chatId,omitempty"`
	Since       string   `json:"since,omitempty"`
	Until       string   `json:"until,omitempty"`
	AllProjects bool     `json:"allProjects,omitempty"`
	Limit       int      `json:"limit,omitempty"`
}

type ChatRows struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated string   `json:"truncated"`
}

func ListChats(options ChatListOptions, intent string) (ChatList, error) {
	return callStructured[ChatList]("listChats", options, intent)
}

func SearchChats(options ChatSearchOptions, intent string) (ChatMatches, error) {
	return callStructured[ChatMatches]("searchChats", options, intent)
}

func ChatStats(options ChatStatsOptions, intent string) (ChatRows, error) {
	return callStructured[ChatRows]("chatStats", options, intent)
}

func QueryChats(sql string, allProjects bool, limit int, intent string) (ChatRows, error) {
	return callStructured[ChatRows]("queryChats", map[string]any{"sql": sql, "allProjects": allProjects, "limit": limit}, intent)
}

func callStructured[T any](tool string, options any, intent string) (T, error) {
	var result T
	data, err := json.Marshal(options)
	if err != nil {
		return result, err
	}
	var args map[string]any
	if err := json.Unmarshal(data, &args); err != nil {
		return result, err
	}
	args["intent"] = intent
	raw, err := callTool(tool, args)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(raw, &result)
	return result, err
}

func (r ChatRows) String() string {
	rows := make([][]string, len(r.Rows))
	for i, row := range r.Rows {
		for _, value := range row {
			rows[i] = append(rows[i], cellText(value))
		}
	}
	return withNote(textTable(r.Columns, rows), r.Truncated)
}

func (l ChatList) String() string {
	rows := make([][]string, len(l.Chats))
	for i, chat := range l.Chats {
		rows[i] = []string{chat.LastActivity, cellText(chat.Title), chat.Kind, fmt.Sprint(chat.Messages), strings.Join(chat.Models, ", "), chat.ProjectRoot, chat.ChatID}
	}
	table := textTable([]string{"last_activity", "title", "kind", "messages", "models", "project", "chatId"}, rows)
	return withNote(table, fmt.Sprintf("%d of %d chats", len(l.Chats), l.Total))
}

func (m ChatMatches) String() string {
	var out strings.Builder
	for _, match := range m.Matches {
		fmt.Fprintf(&out, "%s | %s | %s | %s/%d | chatId %s\n", cellText(match.Title), match.Role, match.CreatedAt, match.Stream, match.Index, match.ChatID)
		out.WriteString("    " + strings.ReplaceAll(strings.TrimSpace(match.Excerpt), "\n", "\n    ") + "\n\n")
	}
	note := fmt.Sprintf("%d of %d matches", len(m.Matches), m.Total)
	if m.Incomplete != "" {
		note += "; " + m.Incomplete
	}
	return withNote(out.String(), note)
}

func withNote(text, note string) string {
	if note == "" {
		return strings.TrimRight(text, "\n")
	}
	return text + "(" + note + ")"
}

func cellText(value any) string {
	switch value := value.(type) {
	case nil:
		return ""
	case float64:
		if value != 0 && value < 0.001 && value > -0.001 {
			return fmt.Sprint(value)
		}
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", value), "0"), ".")
	default:
		return strings.Join(strings.Fields(fmt.Sprint(value)), " ")
	}
}

func textTable(columns []string, rows [][]string) string {
	const widest = 40
	widths := make([]int, len(columns))
	for _, row := range append([][]string{columns}, rows...) {
		for i, cell := range row {
			widths[i] = min(widest, max(widths[i], len([]rune(cell))))
		}
	}
	var out strings.Builder
	write := func(row []string) {
		var line strings.Builder
		for i, cell := range row {
			if i > 0 {
				line.WriteString(" | ")
			}
			line.WriteString(cell + strings.Repeat(" ", max(0, widths[i]-len([]rune(cell)))))
		}
		out.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	write(columns)
	rule := make([]string, len(widths))
	for i, width := range widths {
		rule[i] = strings.Repeat("-", width)
	}
	write(rule)
	for _, row := range rows {
		write(row)
	}
	return out.String()
}

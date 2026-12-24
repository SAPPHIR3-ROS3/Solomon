package chatquery

import (
	"context"
	"strings"

	"github.com/ncruces/go-sqlite3"
)

type Chat struct {
	ChatID       string   `json:"chatId"`
	Title        string   `json:"title"`
	Kind         string   `json:"kind"`
	ParentChatID string   `json:"parentChatId,omitempty"`
	ProjectID    string   `json:"projectId"`
	ProjectRoot  string   `json:"projectRoot,omitempty"`
	CreatedAt    string   `json:"created_at,omitempty"`
	LastActivity string   `json:"last_activity,omitempty"`
	Messages     int      `json:"messages"`
	Models       []string `json:"models,omitempty"`
}

type ListOptions struct {
	Filter
	Title     string
	Subagents bool
	Limit     int
	Offset    int
}

type ChatList struct {
	Total int    `json:"total"`
	Chats []Chat `json:"chats"`
}

func List(ctx context.Context, scope Scope, options ListOptions) (*ChatList, error) {
	conditions, arguments, err := options.conditions("last_activity")
	if err != nil {
		return nil, err
	}
	if !options.Subagents {
		conditions += " AND kind = 'chat'"
	}
	if title := strings.TrimSpace(options.Title); title != "" {
		conditions += ` AND title LIKE :title ESCAPE '\'`
		arguments["title"] = likePattern(title)
	}
	return read(ctx, scope, func(r *reader) (*ChatList, error) {
		result := &ChatList{Chats: []Chat{}}
		err := r.each("SELECT count(*) FROM chats WHERE 1"+conditions, arguments, func(s *sqlite3.Stmt) (bool, error) {
			result.Total = s.ColumnInt(0)
			return true, nil
		})
		if err != nil {
			return nil, err
		}
		arguments["limit"] = clamp(options.Limit, 20, 200)
		arguments["offset"] = max(options.Offset, 0)
		err = r.each(`SELECT chat_id, title, kind, parent_chat_id, project_id, project_root, created_at, last_activity, message_count, models
FROM chats WHERE 1`+conditions+" ORDER BY last_activity DESC, chat_id LIMIT :limit OFFSET :offset", arguments, func(s *sqlite3.Stmt) (bool, error) {
			chat := Chat{
				ChatID: s.ColumnText(0), Title: s.ColumnText(1), Kind: s.ColumnText(2), ParentChatID: s.ColumnText(3),
				ProjectID: s.ColumnText(4), ProjectRoot: s.ColumnText(5), CreatedAt: s.ColumnText(6), LastActivity: s.ColumnText(7),
				Messages: s.ColumnInt(8),
			}
			if models := s.ColumnText(9); models != "" {
				chat.Models = strings.Split(models, ",")
			}
			result.Chats = append(result.Chats, chat)
			return true, nil
		})
		if err != nil {
			return nil, err
		}
		return result, nil
	})
}

func likePattern(text string) string {
	var pattern strings.Builder
	pattern.WriteByte('%')
	for _, char := range text {
		switch {
		case char > 127:
			pattern.WriteByte('_')
		case strings.ContainsRune(`%_\`, char):
			pattern.WriteByte('\\')
			pattern.WriteRune(char)
		default:
			pattern.WriteRune(char)
		}
	}
	pattern.WriteByte('%')
	return pattern.String()
}

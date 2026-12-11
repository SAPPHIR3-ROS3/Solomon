package daemon

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

type ChatMessage struct {
	ID, Role, Content string
	HistoryAvailable  bool
}

func (c *Client) LoadChat(ctx context.Context, project, id string) (Chat, error) {
	path, err := chatPath(project, id)
	if err != nil {
		return Chat{}, err
	}
	resp, err := c.request(ctx, "GET", path, nil, "")
	if err != nil {
		return Chat{}, err
	}
	defer resp.Body.Close()
	var chat Chat
	err = json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&chat)
	if err != nil {
		return Chat{}, err
	}
	for _, entry := range chat.Messages {
		if !entry.HistoryAvailable {
			continue
		}
		history, err := c.request(ctx, "GET", path+"/history", nil, "")
		if err != nil {
			return Chat{}, err
		}
		defer history.Body.Close()
		var earlier struct{ Messages []ChatMessage }
		if err := json.NewDecoder(io.LimitReader(history.Body, 32<<20)).Decode(&earlier); err != nil {
			return Chat{}, err
		}
		chat.Messages = append(earlier.Messages, chat.Messages...)
		break
	}
	return chat, nil
}

func (c *Client) DeleteMessage(ctx context.Context, project, chat, id string) error {
	path, err := chatPath(project, chat)
	if err != nil {
		return err
	}
	raw, ok := strings.CutPrefix(id, "m-")
	n, err := strconv.Atoi(raw)
	if !ok || err != nil || n < 0 || strconv.Itoa(n) != raw {
		return strconv.ErrSyntax
	}
	resp, err := c.request(ctx, "DELETE", path+"/messages/"+id, nil, "")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

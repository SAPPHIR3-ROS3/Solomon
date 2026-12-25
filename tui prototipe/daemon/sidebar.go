package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const (
	SidebarList  = "v1"
	SidebarInbox = "v2"
)

type Sidebar struct {
	Version  string `json:"sidebarVersion"`
	Projects []Project
}

type Activity struct {
	Working   map[string]bool
	Awaiting  map[string]bool
	Subagents map[string][]string
}

type agentNode struct {
	Kind, ID, Status, Provider, RootChatID string
	Children                               []agentNode
}

func (c *Client) get(ctx context.Context, path string, target any) error {
	resp, err := c.request(ctx, http.MethodGet, path, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(target)
}

func (c *Client) send(ctx context.Context, method, path string, body any) error {
	resp, err := c.request(ctx, method, path, body, "")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *Client) Sidebar(ctx context.Context, completedLimit int) (Sidebar, error) {
	var result Sidebar
	if err := c.get(ctx, fmt.Sprintf("/__solomon/projects?chat_limit=%d", completedLimit), &result); err != nil {
		return Sidebar{}, err
	}
	if result.Version != SidebarList {
		result.Version = SidebarInbox
	}
	return result, nil
}

func (c *Client) SetSidebarVersion(ctx context.Context, version string) error {
	if version != SidebarList && version != SidebarInbox {
		return errors.New("sidebar version must be v1 or v2")
	}
	return c.send(ctx, http.MethodPatch, "/__solomon/gui-settings", map[string]any{
		"advanced": map[string]string{"sidebar_version": version},
	})
}

func (c *Client) CompleteChat(ctx context.Context, project, chat string, completed bool) error {
	if _, err := chatPath(project, chat); err != nil {
		return err
	}
	return c.send(ctx, http.MethodPost, "/__solomon/projects/"+url.PathEscape(project)+"/chat-completion", map[string]any{
		"chatID": chat, "completed": completed,
	})
}

func (c *Client) Activity(ctx context.Context) (Activity, error) {
	var payload struct {
		Projects      []struct{ Agents []agentNode }
		AwaitingInput []struct{ ChatID string }
	}
	if err := c.get(ctx, "/__solomon/active-agents", &payload); err != nil {
		return Activity{}, err
	}
	result := Activity{Working: map[string]bool{}, Awaiting: map[string]bool{}, Subagents: map[string][]string{}}
	for _, chat := range payload.AwaitingInput {
		result.Awaiting[chat.ChatID] = true
	}
	for _, project := range payload.Projects {
		for _, node := range project.Agents {
			result.visit(node)
		}
	}
	return result, nil
}

func (a Activity) visit(node agentNode) {
	active := node.Status == "running" || node.Status == "queued"
	switch {
	case node.Kind == "chat":
		if active || len(node.Children) > 0 {
			a.Working[node.ID] = true
		}
	case node.RootChatID != "":
		a.Working[node.RootChatID] = true
		if node.Kind == "subagent" && active {
			a.Subagents[node.RootChatID] = append(a.Subagents[node.RootChatID], node.Provider)
		}
	}
	for _, child := range node.Children {
		a.visit(child)
	}
}

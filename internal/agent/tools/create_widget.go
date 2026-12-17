package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const createWidgetDescription = "Create a widget that shows local files to the user inside your reply. Give the item paths in display order and an optional title. All items must be the same kind of media (image, video, audio or 3D), otherwise the call fails; currently only images are supported, shown as a gallery with a carousel. The files are copied into the conversation and pinned by SHA-256, so the widget always shows exactly these contents; if a copy changes the widget becomes invalid and must be created again. Nothing is shown until you write the returned embed block on its own lines in your reply, where you want it to appear: ```widget, then the ID, then ```. An ID can be shown again anywhere later in the same conversation, including delegated chats. WidgetRequest fields: Items []string, Title. Widget fields: ID, Type, Title, CreatedAt, Embed, Items []WidgetItem{Name, Path, MIME, Width, Height, SizeBytes, SHA256}."

const listWidgetsDescription = "List the widgets of this conversation, oldest first, with their embed block and whether their files are still intact. Show one again by writing its embed block in your reply; an invalid widget must be created again. Widgets fields: Widgets []Widget{ID, Type, Title, CreatedAt, Embed, Valid, Error, Items}, Count."

type createWidgetArgs struct {
	Items []string `json:"items"`
	Title string   `json:"title"`
}

type widgetItemResult struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	MIME      string `json:"mime"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

type widgetResult struct {
	ID        string             `json:"id"`
	Type      string             `json:"type"`
	Title     string             `json:"title,omitempty"`
	CreatedAt time.Time          `json:"created_at"`
	Embed     string             `json:"embed"`
	Valid     *bool              `json:"valid,omitempty"`
	Error     string             `json:"error,omitempty"`
	Items     []widgetItemResult `json:"items"`
}

func execCreateWidget(_ context.Context, env *Env, raw json.RawMessage) (any, error) {
	var args createWidgetArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	projectHex, chatID, err := widgetChat(env)
	if err != nil {
		return nil, fmt.Errorf("createWidget: %w", err)
	}
	sources := make([]string, 0, len(args.Items))
	for _, item := range args.Items {
		if strings.TrimSpace(item) == "" {
			return nil, fmt.Errorf("createWidget: item paths must not be empty")
		}
		path, err := jailedPath(env, item)
		if err != nil {
			return nil, err
		}
		sources = append(sources, path)
	}
	widget, err := widgets.Create(projectHex, chatID, args.Title, sources, time.Now())
	if err != nil {
		return nil, fmt.Errorf("createWidget: %w", err)
	}
	result := widgetToResult(env, widget)
	return map[string]any{
		"id":         result.ID,
		"type":       result.Type,
		"title":      result.Title,
		"created_at": result.CreatedAt,
		"embed":      result.Embed,
		"items":      result.Items,
		"content":    fmt.Sprintf("Created %s widget %s with %d item(s). To show it, write this block on its own lines in your reply:\n%s", widget.Type, widget.ID, len(widget.Items), result.Embed),
	}, nil
}

func execListWidgets(_ context.Context, env *Env, _ json.RawMessage) (any, error) {
	projectHex, chatID, err := widgetChat(env)
	if err != nil {
		return nil, fmt.Errorf("listWidgets: %w", err)
	}
	list, err := widgets.List(projectHex, chatID)
	if err != nil {
		return nil, fmt.Errorf("listWidgets: %w", err)
	}
	out := make([]widgetResult, 0, len(list))
	for _, widget := range list {
		result := widgetToResult(env, widget)
		valid := true
		if err := widgets.Verify(projectHex, chatID, widget); err != nil {
			valid = false
			result.Error = err.Error()
		}
		result.Valid = &valid
		out = append(out, result)
	}
	return map[string]any{"widgets": out, "count": len(out)}, nil
}

func widgetChat(env *Env) (string, string, error) {
	if env == nil || env.ProjHex == "" || env.ChatID == "" {
		return "", "", fmt.Errorf("widgets need a saved chat")
	}
	return env.ProjHex, widgets.RootChat(env.ProjHex, env.ChatID), nil
}

func widgetToResult(env *Env, widget widgets.Widget) widgetResult {
	result := widgetResult{ID: widget.ID, Type: widget.Type, Title: widget.Title, CreatedAt: widget.CreatedAt, Embed: widgets.Embed(widget.ID), Items: make([]widgetItemResult, 0, len(widget.Items))}
	for _, item := range widget.Items {
		result.Items = append(result.Items, widgetItemResult{Name: item.Name, Path: displayPath(env, item.Source), MIME: item.MIME, Width: item.Width, Height: item.Height, SizeBytes: item.Size, SHA256: item.SHA256})
	}
	return result
}

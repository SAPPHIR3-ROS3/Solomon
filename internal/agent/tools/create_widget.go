package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

const createWidgetDescription = "Create a widget shown to the user inside your reply from media files or from a page you write. For common pages prefer the dedicated tools, which need only data: createChart, createForm, createMockup, createCalculator, createExplainer and createComparison. Give either HTML or Items, plus an optional title. " +
	"HTML is one self-contained page (or fragment) shown live in the chat, for interactive pieces that no dedicated tool covers, such as a small game, a custom editor or a dashboard. It runs isolated: inline all CSS and JavaScript and embed images as data URIs; iframes and link elements in the page are ignored. The only way out is solomon.fetch(url), for live data: a GET without credentials that returns a promise of a standard Response, also from a timer (at most 60 requests a minute and 5 MiB each). Declare every address in Network, as []WidgetEndpoint{URL, Intent}: URL without query (any query is allowed on it, and a final /* covers all paths below) and Intent telling the user why the page reads it. The user approves them with the web permissions of the chat; undeclared addresses, redirects to them, and local or private networks are refused, so handle the rejected promise. It starts from the app's dark theme with a transparent background and the CSS variables --color-canvas, --color-surface, --color-surface-raised, --color-border, --color-text, --color-text-muted, --color-accent, --color-accent-contrast, --color-danger and --color-success; a mockup with its own look must set its own background and colors. A widget should be visible all at once: aim for a page that fits the visible chat area (often 500 to 800px high), using columns, tabs or pages for long content. The frame grows to the full height of the content and never shows a scrollbar, so size the page in px rather than vh, make it work from 320px wide, and avoid inner areas that scroll. If the page has to be taller than that, say explicitly in your reply that it does not fit on the screen all at once and the user must scroll to see the rest; the app also marks it. The page has no margin, so add padding when the content should not touch the frame. From a click or other user action, the page can call solomon.reply(text) to put text in the message box, which the user reviews and sends; the page state is not saved. " +
	"Items are file paths in display order, including the chat:// paths returned by generateImage, cropImage and generateVideo: images, shown as a gallery with a carousel, videos (MP4 or WebM), shown as players, or a single .html file. All items must be the same kind of media, otherwise the call fails. " +
	"The intent of the call is saved with the widget and shown to the user, so say what the widget is for. Contents are copied into the conversation, not into the project, and pinned by SHA-256, so the widget always shows exactly these contents; if a copy changes the widget becomes invalid and must be created again. Use exportMedia to save a widget as files. Nothing is shown until you write the returned embed block on its own lines in your reply, where you want it to appear: ```widget, then the ID, then ```. An ID can be shown again anywhere later in the same conversation, including delegated chats. WidgetRequest fields: Items []string, HTML, Title, Network []WidgetEndpoint{URL, Intent}. Widget fields: ID, Type, Title, Intent, Network, CreatedAt, Embed, Items []WidgetItem{Name, Path, MIME, Width, Height, SizeBytes, SHA256}."

const listWidgetsDescription = "List the widgets of this conversation, oldest first, with their embed block and whether their files are still intact. Show one again by writing its embed block in your reply; an invalid widget must be created again. Widgets fields: Widgets []Widget{ID, Type, Title, CreatedAt, Embed, Valid, Error, Items}, Count."

var errNoSavedChat = errors.New("widgets and generated media need a saved chat")

type createWidgetArgs struct {
	Items   []string           `json:"items"`
	HTML    string             `json:"html"`
	Title   string             `json:"title"`
	Intent  string             `json:"intent"`
	Network []widgets.Endpoint `json:"network"`
}

type widgetItemResult struct {
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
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
	Intent    string             `json:"intent,omitempty"`
	Network   []widgets.Endpoint `json:"network,omitempty"`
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
	if args.HTML != "" && len(args.Items) > 0 {
		return nil, fmt.Errorf("createWidget: give either html or items, not both")
	}
	widget, err := createWidget(env, projectHex, chatID, args)
	if err != nil {
		return nil, fmt.Errorf("createWidget: %w", err)
	}
	return createdWidget(env, widget), nil
}

func createdWidget(env *Env, widget widgets.Widget) map[string]any {
	result := widgetToResult(env, widget)
	return map[string]any{
		"id":         result.ID,
		"type":       result.Type,
		"title":      result.Title,
		"intent":     result.Intent,
		"network":    result.Network,
		"created_at": result.CreatedAt,
		"embed":      result.Embed,
		"items":      result.Items,
		"content":    fmt.Sprintf("Created %s widget %s with %d item(s). To show it, write this block on its own lines in your reply:\n%s", widget.Type, widget.ID, len(widget.Items), result.Embed),
	}
}

func createWidget(env *Env, projectHex, chatID string, args createWidgetArgs) (widgets.Widget, error) {
	details := widgets.Details{Title: args.Title, Intent: args.Intent, Network: args.Network}
	if args.HTML != "" {
		return widgets.CreatePage(projectHex, chatID, details, args.HTML, time.Now())
	}
	sources := make([]string, 0, len(args.Items))
	for _, item := range args.Items {
		if strings.TrimSpace(item) == "" {
			return widgets.Widget{}, fmt.Errorf("item paths must not be empty")
		}
		path, err := jailedPath(env, item)
		if err != nil {
			return widgets.Widget{}, err
		}
		sources = append(sources, path)
	}
	return widgets.Create(projectHex, chatID, details, sources, time.Now())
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
	if env == nil {
		return "", "", errNoSavedChat
	}
	chatID := env.ChatID
	if env.CurrentChatID != nil {
		chatID = env.CurrentChatID()
	}
	if env.ProjHex == "" || chatID == "" {
		return "", "", errNoSavedChat
	}
	return env.ProjHex, widgets.RootChat(env.ProjHex, chatID), nil
}

func widgetToResult(env *Env, widget widgets.Widget) widgetResult {
	result := widgetResult{ID: widget.ID, Type: widget.Type, Title: widget.Title, Intent: widget.Intent, Network: widget.Network, CreatedAt: widget.CreatedAt, Embed: widgets.Embed(widget.ID), Items: make([]widgetItemResult, 0, len(widget.Items))}
	for _, item := range widget.Items {
		path := ""
		if item.Source != "" {
			path = displayPath(env, item.Source)
		}
		result.Items = append(result.Items, widgetItemResult{Name: item.Name, Path: path, MIME: item.MIME, Width: item.Width, Height: item.Height, SizeBytes: item.Size, SHA256: item.SHA256})
	}
	return result
}

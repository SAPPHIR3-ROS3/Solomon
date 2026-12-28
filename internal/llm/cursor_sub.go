package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/streamio"
)

var cursorKeyMu sync.Mutex

func (b *cursorSubBackend) cursorAgentKey(ctx context.Context) (string, error) {
	cursorKeyMu.Lock()
	defer cursorKeyMu.Unlock()
	if key := strings.TrimSpace(b.provider.APIKey); strings.HasPrefix(key, "crsr_") || strings.HasPrefix(key, "key_") {
		return key, nil
	}
	return b.mintCursorAgentKey(ctx)
}

func (b *cursorSubBackend) renewCursorAgentKey(ctx context.Context) (string, error) {
	cursorKeyMu.Lock()
	defer cursorKeyMu.Unlock()
	return b.mintCursorAgentKey(ctx)
}

func (b *cursorSubBackend) openCursorAgent(ctx context.Context, open func(key string) (*cursorauth.AgentSession, error)) (*cursorauth.AgentSession, error) {
	key, err := b.cursorAgentKey(ctx)
	if err != nil {
		return nil, err
	}
	session, err := open(key)
	if err != nil && strings.Contains(err.Error(), "token exchange") && (strings.Contains(err.Error(), "status 401") || strings.Contains(err.Error(), "status 403")) {
		key, err = b.renewCursorAgentKey(ctx)
		if err != nil {
			return nil, err
		}
		session, err = open(key)
	}
	return session, err
}

func (b *cursorSubBackend) mintCursorAgentKey(ctx context.Context) (string, error) {
	session, err := config.ResolveCursorSessionBearer(ctx, b.cfg, b.provider)
	if err != nil {
		return "", err
	}
	key, err := cursorauth.MintUserAPIKey(ctx, session)
	if err != nil {
		return "", fmt.Errorf("Cursor subscription API key: %w", err)
	}
	if err := config.UpdateCursorCredentials(b.cfg, b.provider, func(target *config.Provider) { target.APIKey = key }); err != nil {
		return "", fmt.Errorf("save Cursor subscription API key: %w", err)
	}
	return key, nil
}

type cursorPendingTool struct {
	session *cursorauth.AgentSession
	call    cursorauth.AgentToolCall
}

func agentToolsFromDefs(defs []ToolDef) ([]cursorauth.AgentTool, error) {
	tools := make([]cursorauth.AgentTool, 0, len(defs))
	for _, def := range defs {
		if strings.TrimSpace(def.Name) == "" {
			continue
		}
		schema := def.Parameters
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		if len(def.Required) > 0 {
			copySchema := make(map[string]any, len(schema)+1)
			for key, value := range schema {
				copySchema[key] = value
			}
			copySchema["required"] = def.Required
			schema = copySchema
		}
		encoded, err := json.Marshal(schema)
		if err != nil {
			return nil, fmt.Errorf("Cursor tool %s schema: %w", def.Name, err)
		}
		tools = append(tools, cursorauth.AgentTool{Name: def.Name, Description: def.Description, Schema: encoded})
	}
	return tools, nil
}

func cursorImage(path string) (cursorauth.AgentImage, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > 12<<20 {
		return cursorauth.AgentImage{}, false
	}
	mime, ok := images.MIMEForBinary(data)
	if !ok {
		return cursorauth.AgentImage{}, false
	}
	return cursorauth.AgentImage{Data: data, Mime: mime, Filename: filepath.Base(path)}, true
}

func latestCursorUser(messages []chatstore.Message, imageFiles map[int]string) (string, []cursorauth.AgentImage) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != "user" {
			continue
		}
		content := messages[i].APIContent
		if content == "" {
			content = messages[i].Content
		}
		content = chatstore.StripUnresolvedImgPlaceholders(content, imageFiles)
		var text strings.Builder
		var media []cursorauth.AgentImage
		for _, segment := range images.ParseUserContentSegments(content, imageFiles) {
			text.WriteString(segment.Text)
			if segment.ImagePath != "" {
				if image, ok := cursorImage(segment.ImagePath); ok {
					media = append(media, image)
				}
			}
		}
		media = append(media, cursorToolImages(messages[i].ToolImages)...)
		return strings.TrimSpace(text.String()), media
	}
	return "", nil
}

func agentHistory(messages []chatstore.Message, imageFiles map[int]string) ([][]byte, error) {
	lastUser := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			lastUser = i
			break
		}
	}
	if lastUser < 0 {
		return nil, nil
	}
	history := make([][]byte, 0, lastUser)
	toolNames := map[string]string{}
	var pendingImages []any
	flushImages := func() error {
		if len(pendingImages) == 0 {
			return nil
		}
		encoded, err := json.Marshal(map[string]any{"role": "user", "content": pendingImages})
		if err != nil {
			return err
		}
		history = append(history, encoded)
		pendingImages = nil
		return nil
	}
	for _, msg := range messages[:lastUser] {
		if msg.ContextKind == chatstore.RateLimitContextKind {
			continue
		}
		if msg.Role != "tool" {
			if err := flushImages(); err != nil {
				return nil, err
			}
		}
		var parts []any
		content := msg.APIContent
		if content == "" {
			content = msg.Content
		}
		if msg.Role == "user" {
			content = chatstore.StripUnresolvedImgPlaceholders(content, imageFiles)
			for _, segment := range images.ParseUserContentSegments(content, imageFiles) {
				if segment.Text != "" {
					parts = append(parts, map[string]any{"type": "text", "text": segment.Text})
				}
				if segment.ImagePath != "" {
					if image, ok := cursorImage(segment.ImagePath); ok {
						parts = append(parts, map[string]any{"type": "image", "image": base64.StdEncoding.EncodeToString(image.Data), "mimeType": image.Mime})
					}
				}
			}
		} else if content != "" {
			parts = append(parts, map[string]any{"type": "text", "text": content})
		}
		if msg.Role == "assistant" {
			for _, call := range msg.ToolCalls {
				var args map[string]any
				if json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
					args = map[string]any{}
				}
				parts = append(parts, map[string]any{"type": "tool-call", "toolCallId": call.ID, "toolName": call.Name, "args": args})
				toolNames[call.ID] = call.Name
			}
		}
		if msg.Role == "tool" {
			name := toolNames[msg.ToolCallID]
			if name == "" {
				name = "tool"
			}
			parts = []any{map[string]any{"type": "tool-result", "toolCallId": msg.ToolCallID, "toolName": name, "result": map[string]any{"is_error": false, "content": chatstore.ModelToolText(msg)}}}
		}
		for _, image := range msg.ToolImages {
			if image.PresentationOnly {
				continue
			}
			pendingImages = append(pendingImages,
				map[string]any{"type": "text", "text": "Image read by tool: " + image.Path},
				map[string]any{"type": "image", "image": base64.StdEncoding.EncodeToString(image.Data), "mimeType": image.MIMEType},
			)
		}
		if len(parts) == 0 {
			continue
		}
		wire := map[string]any{"role": msg.Role, "content": parts}
		if msg.Role == "tool" {
			wire["id"] = msg.ToolCallID
		}
		encoded, err := json.Marshal(wire)
		if err != nil {
			return nil, err
		}
		history = append(history, encoded)
	}
	if err := flushImages(); err != nil {
		return nil, err
	}
	return history, nil
}

func cursorToolImages(attachments []images.Attachment) []cursorauth.AgentImage {
	var media []cursorauth.AgentImage
	for _, attachment := range attachments {
		if attachment.PresentationOnly {
			continue
		}
		media = append(media, cursorauth.AgentImage{Data: attachment.Data, Mime: attachment.MIMEType, Filename: filepath.Base(attachment.Path)})
	}
	return media
}

// CursorAgentHistoryForTest exposes history encoding without a live Cursor session.
func CursorAgentHistoryForTest(messages []chatstore.Message, imageFiles map[int]string) ([][]byte, error) {
	return agentHistory(messages, imageFiles)
}

func CursorPackedHistoryForTest(messages []chatstore.Message, imageFiles map[int]string) ([][]byte, error) {
	history, err := agentHistory(messages, imageFiles)
	if err != nil {
		return nil, err
	}
	return packHistoryForRun(history), nil
}

func cursorToolResult(messages []chatstore.Message, id string) (chatstore.Message, bool, bool) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "tool" && messages[i].ToolCallID == id {
			content := messages[i].Content
			var payload map[string]any
			_ = json.Unmarshal([]byte(content), &payload)
			failed, _ := payload["is_error"].(bool)
			if message, ok := payload["error"].(string); ok && message != "" {
				failed = true
			}
			return messages[i], failed, true
		}
	}
	return chatstore.Message{}, false, false
}

func (b *cursorSubBackend) selectAgentModel(selected, effort string, fast bool) string {
	selected = strings.TrimSpace(selected)
	if selected == "" {
		selected = "composer-2.5"
	}
	resolved := cursorauth.ResolveChatModelID(selected, effort, fast)
	if resolved == "" {
		resolved = selected
	}
	return cursorauth.AgentWireModel(resolved)
}

func cursorAgentParams(effort string, fast bool) []cursorauth.AgentModelParam {
	params := []cursorauth.AgentModelParam{{ID: "fast", Value: strconv.FormatBool(fast)}}
	effort = strings.ToLower(strings.TrimSpace(effort))
	switch effort {
	case "", "off":
	default:
		params = append(params, cursorauth.AgentModelParam{ID: "reasoning_effort", Value: effort})
	}
	return params
}

func (b *cursorSubBackend) streamAgent(ctx context.Context, model, system string, messages []chatstore.Message, imageFiles map[int]string, defs []ToolDef, out io.Writer, effort string, opts StreamOpts, cacheKey string) (cursorauth.ChatResult, error) {
	if b == nil || b.provider == nil {
		return cursorauth.ChatResult{}, fmt.Errorf("Cursor Sub backend missing provider")
	}
	tools, err := agentToolsFromDefs(defs)
	if err != nil {
		return cursorauth.ChatResult{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	fast := b.cfg != nil && b.cfg.EffectiveFastMode()
	model = b.selectAgentModel(model, effort, fast)
	var session *cursorauth.AgentSession
	var history [][]byte
	if b.pending != nil {
		if result, failed, ok := cursorToolResult(messages, b.pending.call.ID); ok {
			session = b.pending.session
			if err := session.ToolResult(b.pending.call, chatstore.ModelToolText(result), failed, cursorToolImages(result.ToolImages)...); err != nil {
				b.closeAgent(session)
				b.pending = nil
				return cursorauth.ChatResult{}, err
			}
		} else {
			b.closeAgent(b.pending.session)
		}
		b.pending = nil
	}
	if session == nil {
		user, media := latestCursorUser(messages, imageFiles)
		if user == "" && len(media) == 0 {
			return cursorauth.ChatResult{}, fmt.Errorf("Cursor Agent: no user message")
		}
		if user == "" {
			user = "Analyze the attached image."
		}
		history, err = agentHistory(messages, imageFiles)
		if err != nil {
			return cursorauth.ChatResult{}, err
		}
		if b.live != nil && b.live.session != nil && b.live.key == cacheKey && b.live.model == model && b.live.system == system && len(messages) >= b.live.messages && historyPrefix(b.live.sent, history) {
			if err := b.live.session.Continue(user, media); err != nil {
				b.closeAgent(b.live.session)
			} else {
				session = b.live.session
				b.remember(session, cacheKey, model, system, history, len(messages))
			}
		} else if b.live != nil {
			b.closeAgent(b.live.session)
		}
		if session == nil {
			session, err = b.openCursorAgent(ctx, func(key string) (*cursorauth.AgentSession, error) {
				return cursorauth.OpenAgentSession(ctx, key, model, system, user, cursorAgentParams(effort, fast), tools, packHistoryForRun(history), media)
			})
			if err != nil {
				return cursorauth.ChatResult{}, err
			}
			b.remember(session, cacheKey, model, system, history, len(messages))
		}
	}
	result := cursorauth.ChatResult{FinishReason: FinishReasonStop, Usage: cursorauth.ChatUsage{CachedPromptTokens: -1, CacheWriteTokens: -1}}
	rejectedTools := 0
	for {
		event, ok := session.Next(ctx, b.idle)
		if !ok {
			b.closeAgent(session)
			return cursorauth.ChatResult{}, fmt.Errorf("Cursor Agent stream ended before turn completion")
		}
		if event.Err != nil {
			b.closeAgent(session)
			return cursorauth.ChatResult{}, event.Err
		}
		if strings.HasPrefix(event.Unknown, "exec:") || strings.Contains(event.Unknown, "InteractionQuery") {
			b.closeAgent(session)
			return cursorauth.ChatResult{}, fmt.Errorf("Cursor Agent requested unsupported operation %s", event.Unknown)
		}
		if event.Context != nil {
			if err := session.ContextResult(event.Context.ID, event.Context.ExecID, system, tools); err != nil {
				b.closeAgent(session)
				return cursorauth.ChatResult{}, err
			}
		}
		if event.MCPState != nil {
			if err := session.MCPStateResult(*event.MCPState, tools); err != nil {
				b.closeAgent(session)
				return cursorauth.ChatResult{}, err
			}
		}
		if event.Native != nil {
			if err := session.RejectNative(*event.Native); err != nil {
				b.closeAgent(session)
				return cursorauth.ChatResult{}, err
			}
		}
		if event.Query != nil {
			if err := session.RejectQuery(*event.Query); err != nil {
				b.closeAgent(session)
				return cursorauth.ChatResult{}, err
			}
		}
		if event.KV != nil {
			if err := session.KVResult(*event.KV); err != nil {
				b.closeAgent(session)
				return cursorauth.ChatResult{}, err
			}
		}
		if event.Ended && result.Content == "" {
			if text, ok := session.LatestAssistantText(); ok {
				event.Text = text
			}
		}
		if event.Text != "" {
			result.Content += event.Text
			if opts.OnDelta != nil {
				opts.OnDelta("content", event.Text)
			}
			if out != nil {
				stopped, err := streamio.WriteContentLegacy(out, event.Text)
				if err != nil {
					b.closeAgent(session)
					return cursorauth.ChatResult{}, err
				}
				if stopped {
					result.Content = streamio.TruncatedContent(out, result.Content)
					b.closeAgent(session)
					return result, nil
				}
			}
		}
		if event.Thinking != "" {
			if opts.OnDelta != nil {
				opts.OnDelta("reasoning", event.Thinking)
			}
			if opts.ShowThinking && opts.ReasoningSink != nil {
				streamio.WriteReasoningDelta(opts.ReasoningSink, event.Thinking)
			}
		}
		if event.Tool != nil {
			allowed := false
			for _, tool := range tools {
				if tool.Name == event.Tool.Name {
					allowed = true
					break
				}
			}
			if !allowed {
				rejectedTools++
				if rejectedTools > 8 {
					b.closeAgent(session)
					return cursorauth.ChatResult{}, fmt.Errorf("Cursor Agent repeated unavailable tool calls")
				}
				if err := session.ToolResult(*event.Tool, `{"error":"tool unavailable in Solomon"}`, true); err != nil {
					b.closeAgent(session)
					return cursorauth.ChatResult{}, err
				}
				continue
			}
			rejectedTools = 0
			b.pending = &cursorPendingTool{session: session, call: *event.Tool}
			result.ToolCalls = []cursorauth.ChatToolCall{{ID: event.Tool.ID, Name: event.Tool.Name, Arguments: event.Tool.Arguments}}
			result.FinishReason = FinishReasonToolCalls
			return result, nil
		}
		if event.Ended {
			result.Usage = event.Usage
			if history == nil {
				if built, histErr := agentHistory(messages, imageFiles); histErr == nil {
					history = built
				}
			}
			if history != nil {
				b.remember(session, cacheKey, model, system, history, len(messages))
			} else if b.live != nil && b.live.session == session {
				b.live.messages = len(messages)
			}
			return result, nil
		}
	}
}

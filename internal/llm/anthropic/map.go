package anthropic

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/apitype"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

type contentBlock map[string]any

type messageParam struct {
	Role    string         `json:"role"`
	Content []contentBlock `json:"content"`
}

type toolParam struct {
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	InputSchema  map[string]any `json:"input_schema"`
	CacheControl map[string]any `json:"cache_control,omitempty"`
}

func buildTools(defs []apitype.ToolDef) []toolParam {
	var out []toolParam
	for _, d := range defs {
		schema := tooling.SchemaWithRequiredToolIntent(d.Parameters)
		out = append(out, toolParam{
			Name:        d.Name,
			Description: d.Description,
			InputSchema: schema,
		})
	}
	return out
}

func buildMessages(msgs []chatstore.Message, imageFiles map[int]string) []messageParam {
	msgs = apitype.MessagesForAPI(msgs)
	var out []messageParam
	i := 0
	for i < len(msgs) {
		m := msgs[i]
		switch m.Role {
		case "user":
			content := m.Content
			if strings.TrimSpace(m.APIContent) != "" {
				content = m.APIContent
			}
			content = chatstore.StripUnresolvedImgPlaceholders(content, imageFiles)
			blocks := append(userBlocks(content, imageFiles), toolImageBlocks(m.ToolImages)...)
			out = append(out, messageParam{Role: "user", Content: blocks})
			i++
		case "assistant":
			var blocks []contentBlock
			for _, raw := range m.AnthropicThinking {
				var block contentBlock
				if json.Unmarshal(raw, &block) == nil && (block["type"] == "thinking" || block["type"] == "redacted_thinking") {
					blocks = append(blocks, block)
				}
			}
			if c := strings.TrimSpace(chatstore.ScrubLiteralImgPlaceholdersForAPI(m.Content)); c != "" {
				blocks = append(blocks, contentBlock{"type": "text", "text": c})
			}
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, contentBlock{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Name,
					"input": parseToolInput(chatstore.ScrubLiteralImgPlaceholdersForAPI(tc.Arguments)),
				})
			}
			if len(blocks) == 0 {
				blocks = append(blocks, contentBlock{"type": "text", "text": ""})
			}
			out = append(out, messageParam{Role: "assistant", Content: blocks})
			i++
		case "tool":
			var results []contentBlock
			for i < len(msgs) && msgs[i].Role == "tool" {
				tm := msgs[i]
				var content any = chatstore.ScrubLiteralImgPlaceholdersForAPI(chatstore.ModelToolContent(tm.Content))
				if len(tm.ToolImages) > 0 {
					content = append([]contentBlock{{"type": "text", "text": content}}, toolImageBlocks(tm.ToolImages)...)
				}
				results = append(results, contentBlock{
					"type":        "tool_result",
					"tool_use_id": tm.ToolCallID,
					"content":     content,
				})
				i++
			}
			if len(results) > 0 {
				out = append(out, messageParam{Role: "user", Content: results})
			} else {
				i++
			}
		default:
			if c := strings.TrimSpace(m.Content); c != "" {
				out = append(out, messageParam{Role: "user", Content: []contentBlock{{"type": "text", "text": m.Role + ": " + c}}})
			}
			i++
		}
	}
	return out
}

func toolImageBlocks(attachments []images.Attachment) []contentBlock {
	var blocks []contentBlock
	for _, attachment := range attachments {
		if attachment.PresentationOnly {
			continue
		}
		blocks = append(blocks,
			contentBlock{"type": "text", "text": "Image read by tool: " + attachment.Path},
			contentBlock{"type": "image", "source": map[string]any{
				"type": "base64", "media_type": attachment.MIMEType,
				"data": base64.StdEncoding.EncodeToString(attachment.Data),
			}},
		)
	}
	return blocks
}

func userBlocks(content string, imageFiles map[int]string) []contentBlock {
	segs := images.ParseUserContentSegments(content, imageFiles)
	var blocks []contentBlock
	for _, seg := range segs {
		if seg.Text != "" {
			blocks = append(blocks, contentBlock{"type": "text", "text": seg.Text})
		}
		if seg.ImagePath != "" {
			if b := imageBlockFromFile(seg.ImagePath); b != nil {
				blocks = append(blocks, b)
			}
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, contentBlock{"type": "text", "text": ""})
	}
	return blocks
}

func imageBlockFromFile(path string) contentBlock {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	mime, ok := images.MIMEForBinary(data)
	if !ok {
		return nil
	}
	return contentBlock{
		"type": "image",
		"source": map[string]any{
			"type":       "base64",
			"media_type": mime,
			"data":       base64.StdEncoding.EncodeToString(data),
		},
	}
}

func parseToolInput(args string) map[string]any {
	args = strings.TrimSpace(args)
	if args == "" {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(args), &m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func applyPromptCache(body map[string]any) {
	if body == nil {
		return
	}
	switch system := body["system"].(type) {
	case string:
		if text := strings.TrimSpace(system); text != "" {
			body["system"] = []contentBlock{{"type": "text", "text": text, "cache_control": ephemeralCache()}}
		}
	case []contentBlock:
		markLastBlock(system)
	}
	if tools, ok := body["tools"].([]toolParam); ok && len(tools) > 0 {
		tools[len(tools)-1].CacheControl = ephemeralCache()
		body["tools"] = tools
	}
	if messages, ok := body["messages"].([]messageParam); ok && len(messages) > 0 {
		markLastBlock(messages[len(messages)-1].Content)
	}
}

func ephemeralCache() map[string]any {
	return map[string]any{"type": "ephemeral"}
}

func markLastBlock(blocks []contentBlock) {
	if len(blocks) == 0 {
		return
	}
	blocks[len(blocks)-1]["cache_control"] = ephemeralCache()
}

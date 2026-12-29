package llm

import (
	"encoding/base64"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/atmention"
	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/images"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/llm/promptparts"
	"github.com/openai/openai-go/v2"
	"github.com/openai/openai-go/v2/packages/param"
	"github.com/openai/openai-go/v2/shared"
)

func PromptDisplaySplit(system string, msgs []chatstore.Message, apiPromptTokens int64) (contextTok int64, lastUserTok int64) {
	return promptparts.PromptDisplaySplit(system, msgs, apiPromptTokens)
}

func UsagePromptParts(system string, msgs []chatstore.Message, promptTokens int64, cachedPromptTokens int64) (contextTok int64, lastUserTok int64, contextEstimated bool) {
	return promptparts.UsagePromptParts(system, msgs, promptTokens, cachedPromptTokens)
}

func ApplyMaxResponseTokens(cfg *config.Root, p *openai.ChatCompletionNewParams) {
	if cfg == nil || cfg.MaxResponseTokens < 1 {
		return
	}
	p.MaxCompletionTokens = param.NewOpt(int64(cfg.MaxResponseTokens))
}

func ApplyReasoningDisable(p *openai.ChatCompletionNewParams) {
	if p == nil {
		return
	}
	p.ReasoningEffort = shared.ReasoningEffort("none")
	p.SetExtraFields(reasoningDisableExtras())
}

func ApplyChatReasoning(cfg *config.Root, p *openai.ChatCompletionNewParams, forceDisable bool) {
	ApplyChatReasoningWithEffort(cfg, p, forceDisable, "")
}

func ApplyChatReasoningWithEffort(cfg *config.Root, p *openai.ChatCompletionNewParams, forceDisable bool, override string) {
	if p == nil {
		return
	}
	extras := map[string]any{}
	applyFastModeParams(cfg, p, extras)
	if forceDisable {
		p.ReasoningEffort = shared.ReasoningEffort("none")
		addReasoningDisableExtras(extras)
		applyChatExtraFields(cfg, p, extras)
		return
	}
	if canonical, err := config.ParseReasoningEffortToken(override); strings.TrimSpace(override) != "" && err == nil {
		p.ReasoningEffort = shared.ReasoningEffort(canonical)
		if canonical == "none" {
			addReasoningDisableExtras(extras)
		}
		clampCursorReasoning(cfg, p, extras)
		applyChatExtraFields(cfg, p, extras)
		return
	}
	if cfg == nil {
		applyChatExtraFields(cfg, p, extras)
		return
	}
	if eff := cfg.GlobalReasoningEffort(); eff != "" {
		p.ReasoningEffort = eff
	}
	if cfg.ReasoningEffortIsNone() {
		addReasoningDisableExtras(extras)
	}
	clampCursorReasoning(cfg, p, extras)
	applyChatExtraFields(cfg, p, extras)
}

func ApplySimpleReasoning(cfg *config.Root, p *openai.ChatCompletionNewParams, forceDisable bool) {
	if p == nil {
		return
	}
	extras := map[string]any{}
	applyFastModeParams(cfg, p, extras)
	if forceDisable {
		p.ReasoningEffort = shared.ReasoningEffort("none")
		addReasoningDisableExtras(extras)
	}
	applyChatExtraFields(cfg, p, extras)
}

func reasoningDisableExtras() map[string]any {
	extras := map[string]any{}
	addReasoningDisableExtras(extras)
	return extras
}

func addReasoningDisableExtras(extras map[string]any) {
	extras["enable_thinking"] = false
	extras["chat_template_kwargs"] = map[string]any{
		"enable_thinking": false,
	}
}

func FastModeAvailable(provider *config.Provider, model string) bool {
	return config.FastModeSupportedByProvider(provider) && (!provider.IsCursorSub() || cursorauth.ModelSupportsFast(model))
}

func applyFastModeParams(cfg *config.Root, params *openai.ChatCompletionNewParams, extras map[string]any) {
	if cfg == nil || params == nil {
		return
	}
	provider := config.ProviderByName(cfg, cfg.Current.Provider)
	if !config.FastModeSupportedByProvider(provider) {
		return
	}
	if !FastModeAvailable(provider, cfg.Current.Model) {
		extras["solomon_fast_mode"] = false
		return
	}
	if provider.IsChatGPTSub() {
		if cfg.EffectiveFastMode() {
			// OpenAI's ChatGPT/Codex subscription calls this Fast mode in the
			// UI and accepts the Priority tier on the wire.
			extras["service_tier"] = "priority"
		}
		return
	}
	// Cursor's sidecar consumes this Solomon-specific flag and needs an
	// explicit false value when the user disables Fast mode.
	extras["solomon_fast_mode"] = cfg.EffectiveFastMode()
}

func clampCursorReasoning(cfg *config.Root, p *openai.ChatCompletionNewParams, extras map[string]any) {
	if cfg == nil || p == nil {
		return
	}
	provider := config.ProviderByName(cfg, cfg.Current.Provider)
	if provider == nil || !provider.IsCursorSub() {
		return
	}
	if capability := config.ModelReasoning(provider, cfg.Current.Model); capability.Known {
		p.ReasoningEffort = shared.ReasoningEffort(capability.Resolve(string(p.ReasoningEffort)))
		if p.ReasoningEffort == "none" {
			addReasoningDisableExtras(extras)
		} else {
			delete(extras, "enable_thinking")
			delete(extras, "chat_template_kwargs")
		}
		return
	}
	switch cursorauth.ThinkingMode(cfg.Current.Model) {
	case "none":
		p.ReasoningEffort = shared.ReasoningEffort("none")
		addReasoningDisableExtras(extras)
	case "toggle":
		if string(p.ReasoningEffort) == "" || string(p.ReasoningEffort) == "none" {
			p.ReasoningEffort = shared.ReasoningEffort("none")
			addReasoningDisableExtras(extras)
			return
		}
		p.ReasoningEffort = shared.ReasoningEffort("high")
	}
}

func ApplyPromptCache(p *openai.ChatCompletionNewParams, key string) {
	key = strings.TrimSpace(key)
	if p == nil || key == "" {
		return
	}
	setExtraField(p, "prompt_cache_key", key)
}

func setExtraField(p *openai.ChatCompletionNewParams, name string, value any) {
	extras := make(map[string]any, len(p.ExtraFields())+1)
	maps.Copy(extras, p.ExtraFields())
	extras[name] = value
	p.SetExtraFields(extras)
}

func applyChatExtraFields(cfg *config.Root, p *openai.ChatCompletionNewParams, extras map[string]any) {
	if cfg != nil {
		capability := config.ModelReasoning(config.ProviderByName(cfg, cfg.Current.Provider), cfg.Current.Model)
		if capability.Known && (p.ReasoningEffort != "" || len(capability.Levels) == 0) {
			p.ReasoningEffort = shared.ReasoningEffort(capability.Resolve(string(p.ReasoningEffort)))
			if p.ReasoningEffort == "none" {
				addReasoningDisableExtras(extras)
			} else {
				delete(extras, "enable_thinking")
				delete(extras, "chat_template_kwargs")
			}
		}
	}
	if len(extras) == 0 {
		return
	}
	p.SetExtraFields(extras)
}

func ImagePlaceholder(seq int, imagePath string) string {
	_ = imagePath
	return images.PlaceholderBuffer(seq)
}

// MessageParams builds OpenAI API message params from chatstore messages.
// If imageFiles is non-nil and contains entries for [img-<n>] placeholders
// found in user messages, those placeholders are replaced with image content parts.
func assistantCacheExtras(m chatstore.Message, includeEncryptedReasoning bool) map[string]any {
	extras := map[string]any{}
	if rt := strings.TrimSpace(chatstore.ScrubLiteralImgPlaceholdersForAPI(m.ReasoningText)); rt != "" {
		extras["reasoning_content"] = rt
	}
	if enc := strings.TrimSpace(m.ReasoningEncrypted); includeEncryptedReasoning && enc != "" {
		extras["reasoning_encrypted_content"] = enc
	}
	if item := strings.TrimSpace(m.ReasoningItem); item != "" {
		extras["reasoning_item"] = item
	}
	return extras
}

func MessageParams(system string, msgs []chatstore.Message, imageFiles map[int]string) []openai.ChatCompletionMessageParamUnion {
	return MessageParamsWithEncryptedReasoning(system, msgs, imageFiles, true)
}

func MessageParamsWithEncryptedReasoning(system string, msgs []chatstore.Message, imageFiles map[int]string, includeEncryptedReasoning bool) []openai.ChatCompletionMessageParamUnion {
	return messageParams(system, msgs, imageFiles, includeEncryptedReasoning, nil)
}

func messageParams(system string, msgs []chatstore.Message, imageFiles map[int]string, includeEncryptedReasoning bool, videos *VideoInput) []openai.ChatCompletionMessageParamUnion {
	msgs = MessagesForAPI(msgs)
	out := []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(system)}
	var pendingImages []openai.ChatCompletionContentPartUnionParam
	flushImages := func() {
		if len(pendingImages) > 0 {
			out = append(out, openai.UserMessage(pendingImages))
			pendingImages = nil
		}
	}
	for _, m := range msgs {
		// Keep all tool replies adjacent to their assistant tool-call batch.
		// Chat Completions accepts images in user messages, not tool messages.
		if m.Role != "tool" {
			flushImages()
		}
		switch m.Role {
		case "assistant":
			if len(m.ToolCalls) > 0 {
				ap := openai.ChatCompletionAssistantMessageParam{}
				if m.Content != "" {
					ap.Content.OfString = param.NewOpt(chatstore.ScrubLiteralImgPlaceholdersForAPI(m.Content))
				}
				if extras := assistantCacheExtras(m, includeEncryptedReasoning); len(extras) > 0 {
					ap.SetExtraFields(extras)
				}
				for _, tc := range m.ToolCalls {
					ap.ToolCalls = append(ap.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
						OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
							ID:   tc.ID,
							Type: "function",
							Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
								Name:      tc.Name,
								Arguments: chatstore.ScrubLiteralImgPlaceholdersForAPI(tc.Arguments),
							},
						},
					})
				}
				out = append(out, openai.ChatCompletionMessageParamUnion{OfAssistant: &ap})
				continue
			}
			if extras := assistantCacheExtras(m, includeEncryptedReasoning); len(extras) > 0 {
				ap := openai.ChatCompletionAssistantMessageParam{}
				ap.Content.OfString = param.NewOpt(chatstore.ScrubLiteralImgPlaceholdersForAPI(m.Content))
				ap.SetExtraFields(extras)
				out = append(out, openai.ChatCompletionMessageParamUnion{OfAssistant: &ap})
				continue
			}
			out = append(out, openai.AssistantMessage(chatstore.ScrubLiteralImgPlaceholdersForAPI(m.Content)))
		case "tool":
			out = append(out, openai.ToolMessage(chatstore.ScrubLiteralImgPlaceholdersForAPI(chatstore.ModelToolText(m)), m.ToolCallID))
			pendingImages = append(pendingImages, toolImageContentParts(m.ToolImages)...)
		case "user":
			content := m.Content
			if strings.TrimSpace(m.APIContent) != "" {
				content = m.APIContent
			}
			content = chatstore.StripUnresolvedImgPlaceholders(content, imageFiles)
			parts := userContentParts(content, imageFiles, videos)
			parts = append(parts, toolImageContentParts(m.ToolImages)...)
			if len(parts) == 0 {
				out = append(out, openai.UserMessage(""))
				continue
			}
			if len(parts) == 1 && parts[0].OfText != nil {
				out = append(out, openai.UserMessage(*parts[0].GetText()))
				continue
			}
			out = append(out, openai.UserMessage(parts))
		default:
			out = append(out, openai.UserMessage(m.Role+": "+m.Content))
		}
	}
	flushImages()
	return out
}

func toolImageContentParts(attachments []images.Attachment) []openai.ChatCompletionContentPartUnionParam {
	var parts []openai.ChatCompletionContentPartUnionParam
	for _, attachment := range attachments {
		if attachment.PresentationOnly {
			continue
		}
		parts = append(parts, openai.TextContentPart("Image read by tool: "+attachment.Path))
		parts = append(parts, openai.ChatCompletionContentPartUnionParam{
			OfImageURL: &openai.ChatCompletionContentPartImageParam{
				ImageURL: openai.ChatCompletionContentPartImageImageURLParam{
					URL: "data:" + attachment.MIMEType + ";base64," + base64.StdEncoding.EncodeToString(attachment.Data),
				},
			},
		})
	}
	return parts
}

func BuildUserContentParts(content string, imageFiles map[int]string) []openai.ChatCompletionContentPartUnionParam {
	return userContentParts(content, imageFiles, nil)
}

func userContentParts(content string, imageFiles map[int]string, videos *VideoInput) []openai.ChatCompletionContentPartUnionParam {
	content = chatstore.StripUnresolvedImgPlaceholders(content, imageFiles)
	segs := images.ParseUserMediaSegments(content, imageFiles, videos.accepts)
	if len(segs) == 0 {
		return []openai.ChatCompletionContentPartUnionParam{openai.TextContentPart("")}
	}
	var parts []openai.ChatCompletionContentPartUnionParam
	for _, seg := range segs {
		if seg.Text != "" {
			parts = append(parts, openai.TextContentPart(seg.Text))
		}
		if seg.ImagePath != "" {
			if part := imageContentPartFromFile(seg.ImagePath); part != nil {
				parts = append(parts, *part)
			}
		}
		if seg.VideoPath != "" {
			if part := videos.part(seg.VideoPath); part != nil {
				parts = append(parts, *part)
			}
		}
	}
	if len(parts) == 0 {
		return []openai.ChatCompletionContentPartUnionParam{openai.TextContentPart("")}
	}
	return parts
}

func imageContentPartFromFile(path string) *openai.ChatCompletionContentPartUnionParam {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	mime, ok := images.MIMEForBinary(data)
	if !ok {
		return nil
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	url := fmt.Sprintf("data:%s;base64,%s", mime, b64)
	return &openai.ChatCompletionContentPartUnionParam{
		OfImageURL: &openai.ChatCompletionContentPartImageParam{
			ImageURL: openai.ChatCompletionContentPartImageImageURLParam{
				URL: url,
			},
		},
	}
}

func JumpLeftOverAtomicReplToken(line []rune, pos int) int {
	if p := JumpLeftOverImgTag(line, pos); p >= 0 {
		return p
	}
	return atmention.JumpLeftOverTag(line, pos)
}

func JumpRightOverAtomicReplToken(line []rune, pos int) int {
	if p := JumpRightOverImgTag(line, pos); p >= 0 {
		return p
	}
	return atmention.JumpRightOverTag(line, pos)
}

func BackspaceOverAtomicReplToken(line []rune, pos int) ([]rune, int, bool) {
	if newLine, newPos, ok := BackspaceOverImgTag(line, pos); ok {
		return newLine, newPos, true
	}
	return atmention.DeleteTagAt(line, pos)
}

func DeleteForwardOverAtomicReplToken(line []rune, pos int) ([]rune, int, bool) {
	if newLine, newPos, ok := DeleteForwardOverImgTag(line, pos); ok {
		return newLine, newPos, true
	}
	return atmention.DeleteTagForward(line, pos)
}

func JumpLeftOverImgTag(line []rune, pos int) int {
	if pos <= 0 {
		return -1
	}
	for _, b := range images.ImgTagRuneBounds(line) {
		if pos > b.Start && pos <= b.End {
			return b.Start
		}
	}
	return -1
}

func JumpRightOverImgTag(line []rune, pos int) int {
	if pos >= len(line) {
		return -1
	}
	for _, b := range images.ImgTagRuneBounds(line) {
		if pos > b.Start && pos < b.End {
			return b.End
		}
		if pos == b.Start {
			return b.End
		}
	}
	return -1
}

func BackspaceOverImgTag(line []rune, pos int) ([]rune, int, bool) {
	if newLine, newPos, ok := images.DeleteImgTagAt(line, pos); ok {
		return newLine, newPos, true
	}
	return images.BackspaceImgFragment(line, pos)
}

func DeleteForwardOverImgTag(line []rune, pos int) ([]rune, int, bool) {
	return images.DeleteImgTagForward(line, pos)
}

func PopulateAssistantTurnUsage(dst *chatstore.Message, system string, msgsPrior []chatstore.Message, u UsageStats) {
	if dst == nil {
		return
	}
	_, usrTok, _ := UsagePromptParts(system, msgsPrior, u.PromptTokens, u.CachedPromptTokens)
	dst.UserPromptTokens = usrTok
	dst.ReasoningTokens = u.ReasoningTokens
	dst.ResponseTokens = u.ResponseTokens
	dst.TurnTotalTokens = u.TotalTokens
	dst.PromptTokens = u.PromptTokens
	dst.CacheUsageTracked = true
	dst.CachedPromptTokens = u.CachedPromptTokens
	dst.CacheCreationPromptTokens = u.CacheCreationPromptTokens
	dst.OutputTPS = u.OutputTPS
	dst.TTFTSecs = u.TTFTSecs
	dst.ReasoningStreamSecs = u.ReasoningStreamSecs
	dst.PromptTPS = u.PromptTPS
	dst.TurnWallSecs = u.TurnWallSecs
}

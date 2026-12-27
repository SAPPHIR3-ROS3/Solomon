package config

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/anthropic/claude"
	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/openai/codex"
)

const (
	ProviderNameChatGPTSub  = "ChatGPT Sub"
	ProviderNameClaudeSub   = "Claude Sub"
	ProviderNameCursorAPI   = "Cursor API"
	ProviderNameCursorSub   = "Cursor Sub"
	CursorAPIDefaultModelID = "composer-2.5"

	AnthropicPlatformBase = "https://api.anthropic.com"

	AuthKindAPIKey       = "api_key"
	AuthKindOAuthChatGPT = "oauth_chatgpt"
	AuthKindOAuthClaude  = "oauth_claude"
	AuthKindOAuthCursor  = "oauth_cursor"
	AuthKindCursorAPI    = "cursor_api"

	AnthropicClaudeCodeOAuthTokenPrefix = "sk-ant-oat"
)

var chatGPTSubModelDenylistPrefixes = []string{
	"gpt-image",
	"gpt-realtime",
	"gpt-audio",
}

type OAuthTokenSet struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	AccountID    string
}

func IsOAuthAuthKind(kind string) bool {
	switch strings.TrimSpace(kind) {
	case AuthKindOAuthChatGPT, AuthKindOAuthClaude, AuthKindOAuthCursor:
		return true
	default:
		return false
	}
}

func (p *Provider) EffectiveAuthKind() string {
	if p == nil {
		return AuthKindAPIKey
	}
	switch strings.TrimSpace(p.AuthKind) {
	case AuthKindOAuthChatGPT:
		return AuthKindOAuthChatGPT
	case AuthKindOAuthClaude:
		return AuthKindOAuthClaude
	case AuthKindOAuthCursor:
		return AuthKindOAuthCursor
	case AuthKindCursorAPI:
		return AuthKindCursorAPI
	default:
		return AuthKindAPIKey
	}
}

func (p *Provider) IsCursorAPI() bool {
	return p != nil && p.Name != ProviderNameCursorSub && p.EffectiveAuthKind() == AuthKindCursorAPI
}

func (p *Provider) IsCursorSub() bool {
	return p != nil && p.Name == ProviderNameCursorSub && p.EffectiveAuthKind() == AuthKindOAuthCursor
}

func migrateMisnamedCursorSub(r *Root) {
	if r == nil || r.Providers == nil {
		return
	}
	p := r.Providers[ProviderNameCursorAPI]
	if p != nil && p.EffectiveAuthKind() == AuthKindOAuthCursor {
		if r.Providers[ProviderNameCursorSub] == nil {
			sub := *p
			sub.Name = ProviderNameCursorSub
			sub.APIKey = ""
			r.Providers[ProviderNameCursorSub] = &sub
		}
		remapProviderName(r, ProviderNameCursorAPI, ProviderNameCursorSub)
		delete(r.Providers, ProviderNameCursorAPI)
	}
	if sub := r.Providers[ProviderNameCursorSub]; sub != nil {
		EnsureCursorSubBaseURL(sub)
	}
}

func remapProviderName(r *Root, from, to string) {
	if r == nil || from == "" || to == "" || from == to {
		return
	}
	if strings.TrimSpace(r.Current.Provider) == from {
		r.Current.Provider = to
	}
	if r.RecentModels != nil {
		if models, ok := r.RecentModels[from]; ok {
			r.RecentModels[to] = append(append([]string{}, r.RecentModels[to]...), models...)
			delete(r.RecentModels, from)
		}
	}
	if r.HiddenModels != nil {
		if models, ok := r.HiddenModels[from]; ok {
			r.HiddenModels[to] = append(append([]string{}, r.HiddenModels[to]...), models...)
			delete(r.HiddenModels, from)
		}
	}
}

func CursorAPIConfigured(r *Root) bool {
	if r == nil {
		return false
	}
	for _, p := range ProviderList(r) {
		if p.IsCursorAPI() && ProviderCredentialsReady(&p) {
			return true
		}
	}
	return false
}

func (p *Provider) IsOAuthProvider() bool {
	return p != nil && IsOAuthAuthKind(p.EffectiveAuthKind())
}

func (p *Provider) IsChatGPTSub() bool {
	return p != nil && p.Name == ProviderNameChatGPTSub && p.EffectiveAuthKind() == AuthKindOAuthChatGPT
}

func (p *Provider) IsClaudeSub() bool {
	return p != nil && p.Name == ProviderNameClaudeSub && p.EffectiveAuthKind() == AuthKindOAuthClaude
}

var ErrClaudeCodeOAuthToken = errors.New("Claude Code OAuth tokens (sk-ant-oat…) are not API keys: connect Claude Sub or use a Claude Console API key (/connect)")

func IsAnthropicClaudeCodeOAuthToken(token string) bool {
	return strings.HasPrefix(strings.TrimSpace(token), AnthropicClaudeCodeOAuthTokenPrefix)
}

func oauthCredentialsReady(p *Provider) bool {
	if p == nil {
		return false
	}
	if p.EffectiveAuthKind() == AuthKindOAuthCursor {
		return cursorSessionToken(p) != "" || strings.TrimSpace(p.OAuthRefreshToken) != "" || strings.TrimSpace(p.APIKey) != ""
	}
	if p.IsClaudeSub() {
		// The official Claude CLI owns the subscription login; the sidecar reports when it is missing.
		return true
	}
	if strings.TrimSpace(p.OAuthAccessToken) != "" {
		return true
	}
	return strings.TrimSpace(p.OAuthRefreshToken) != ""
}

func ProviderCredentialsReady(p *Provider) bool {
	if p == nil || strings.TrimSpace(p.BaseURL) == "" {
		return false
	}
	if p.SecretProblem != "" {
		// Set up, but its secrets are withheld: a request reports why.
		return true
	}
	if p.IsOAuthProvider() {
		return oauthCredentialsReady(p)
	}
	if p.IsCursorAPI() {
		return strings.TrimSpace(p.APIKey) != ""
	}
	return strings.TrimSpace(p.APIKey) != ""
}

func AppendOrUpdateProvider(r *Root, p Provider) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return
	}
	setProviderOnRoot(r, name, p)
	if r != nil {
		markEntered(r, name)
	}
}

func ModelPassesChatGPTSubFilter(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	if m == "" {
		return false
	}
	for _, prefix := range chatGPTSubModelDenylistPrefixes {
		if strings.HasPrefix(m, prefix) {
			return false
		}
	}
	if strings.HasPrefix(m, "gpt") {
		return true
	}
	for _, kw := range []string{"sol", "terra", "luna", "codex"} {
		if strings.Contains(m, kw) {
			return true
		}
	}
	return false
}

func ModelPassesChatGPTSubPickerFilter(modelID string) bool {
	if !ModelPassesChatGPTSubFilter(modelID) {
		return false
	}
	for _, seg := range strings.Split(strings.ToLower(strings.TrimSpace(modelID)), "-") {
		if seg == "pro" {
			return false
		}
	}
	return true
}

func ModelPassesClaudeSubFilter(modelID string) bool {
	m := strings.ToLower(strings.TrimSpace(modelID))
	return strings.HasPrefix(m, "claude-")
}

// FilterClaudeSubModels drops SDK aliases such as "opus" or "default" and duplicates.
func FilterClaudeSubModels(ids []string) []string {
	var out []string
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || !ModelPassesClaudeSubFilter(id) {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func (p *Provider) oauthExpiresAt() (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	s := strings.TrimSpace(p.OAuthExpiresAt)
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (p *Provider) oauthAccessExpired(now time.Time) bool {
	exp, ok := p.oauthExpiresAt()
	if !ok {
		return strings.TrimSpace(p.OAuthAccessToken) == ""
	}
	return now.Add(3 * time.Minute).After(exp)
}

func applyOAuthTokens(p *Provider, kind string, t OAuthTokenSet) {
	if p == nil {
		return
	}
	p.AuthKind = kind
	p.APIKey = ""
	p.OAuthAccessToken = t.AccessToken
	p.OAuthRefreshToken = t.RefreshToken
	if !t.ExpiresAt.IsZero() {
		p.OAuthExpiresAt = t.ExpiresAt.UTC().Format(time.RFC3339)
	} else {
		p.OAuthExpiresAt = ""
	}
	p.OAuthAccountID = t.AccountID
}

func ApplyOAuthTokens(p *Provider, t codex.TokenSet) {
	applyOAuthTokens(p, AuthKindOAuthChatGPT, OAuthTokenSet{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		ExpiresAt:    t.ExpiresAt,
		AccountID:    t.AccountID,
	})
}

func ApplyClaudeOAuthTokens(p *Provider, t claude.TokenSet) {
	applyOAuthTokens(p, AuthKindOAuthClaude, OAuthTokenSet{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		ExpiresAt:    t.ExpiresAt,
	})
}

// MissingAPIKey reports whether p signs in with an API key that is not available.
func MissingAPIKey(p *Provider) bool {
	switch p.EffectiveAuthKind() {
	case AuthKindOAuthChatGPT, AuthKindOAuthClaude, AuthKindOAuthCursor:
		return false
	}
	return strings.TrimSpace(p.APIKey) == ""
}

func missingAPIKey(p *Provider) error {
	if reason := vaultProblem(); reason != "" {
		return fmt.Errorf("%s: missing API key: Solomon cannot read the vault, where the key may be saved (%s)", p.Name, reason)
	}
	return fmt.Errorf("%s: missing API key: none is saved for this provider; add it with /connect", p.Name)
}

func ResolveProviderBearer(ctx context.Context, r *Root, p *Provider) (string, error) {
	if p == nil {
		return "", errors.New("nil provider")
	}
	if p.SecretProblem != "" {
		return "", fmt.Errorf("%s: %s", p.Name, p.SecretProblem)
	}
	switch p.EffectiveAuthKind() {
	case AuthKindOAuthChatGPT:
		return resolveChatGPTOAuthBearer(ctx, r, p)
	case AuthKindOAuthClaude:
		return resolveClaudeOAuthBearer(ctx, r, p)
	case AuthKindOAuthCursor:
		return resolveCursorOAuthBearer(ctx, r, p)
	default:
		key := strings.TrimSpace(p.APIKey)
		if key == "" {
			return "", missingAPIKey(p)
		}
		if p.IsAnthropic() && IsAnthropicClaudeCodeOAuthToken(key) {
			return "", fmt.Errorf("%s: %w", p.Name, ErrClaudeCodeOAuthToken)
		}
		return key, nil
	}
}

func EnsureChatGPTSubBaseURL(p *Provider) {
	if p == nil || !p.IsChatGPTSub() {
		return
	}
	if strings.Contains(strings.ToLower(p.BaseURL), "api.openai.com") {
		if norm, err := NormalizeAPIBase(codex.ChatGPTSubAPIBase); err == nil {
			p.BaseURL = norm
		}
	}
}

func EnsureClaudeSubBaseURL(p *Provider) {
	if p == nil || !p.IsClaudeSub() {
		return
	}
	if norm, err := NormalizeAnthropicBase(AnthropicPlatformBase); err == nil {
		p.BaseURL = norm
	}
}

func CursorSubChatBase() string {
	norm, err := NormalizeAPIBase(cursorauth.APIBase)
	if err != nil {
		return "https://api2.cursor.sh/v1/"
	}
	return norm
}

func EnsureCursorSubBaseURL(p *Provider) {
	if p == nil || !p.IsCursorSub() {
		return
	}
	p.BaseURL = CursorSubChatBase()
}

func NewClaudeSubProvider(tokens claude.TokenSet) (Provider, error) {
	norm, err := NormalizeAnthropicBase(AnthropicPlatformBase)
	if err != nil {
		return Provider{}, err
	}
	p := Provider{
		Name:        ProviderNameClaudeSub,
		BaseURL:     norm,
		APIProtocol: APIProtocolAnthropic,
	}
	ApplyClaudeOAuthTokens(&p, tokens)
	return p, nil
}

func NewChatGPTSubProvider(baseURL string, tokens codex.TokenSet) (Provider, error) {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = codex.ChatGPTSubAPIBase
	}
	norm, err := NormalizeAPIBase(baseURL)
	if err != nil {
		return Provider{}, err
	}
	p := Provider{
		Name:        ProviderNameChatGPTSub,
		BaseURL:     norm,
		APIProtocol: APIProtocolOpenAI,
	}
	ApplyOAuthTokens(&p, tokens)
	return p, nil
}

package config

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	cursorauth "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

func ApplyCursorOAuthTokens(p *Provider, t cursorauth.TokenSet) {
	keepKey := strings.TrimSpace(p.APIKey)
	if strings.TrimSpace(t.APIKey) != "" {
		keepKey = strings.TrimSpace(t.APIKey)
	}
	applyOAuthTokens(p, AuthKindOAuthCursor, OAuthTokenSet{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		ExpiresAt:    t.ExpiresAt,
	})
	p.APIKey = keepKey
}

func ResolveCursorSessionBearer(ctx context.Context, r *Root, p *Provider) (string, error) {
	return resolveCursorSessionBearer(ctx, r, p)
}

func resolveCursorOAuthBearer(ctx context.Context, r *Root, p *Provider) (string, error) {
	if key := strings.TrimSpace(p.APIKey); key != "" {
		return key, nil
	}
	return resolveCursorSessionBearer(ctx, r, p)
}

func cursorSessionToken(p *Provider) string {
	if p == nil {
		return ""
	}
	for _, candidate := range []string{p.OAuthAccessToken, p.APIKey} {
		tok := strings.TrimSpace(candidate)
		if tok == "" || strings.HasPrefix(strings.ToLower(tok), "crsr_") {
			continue
		}
		return tok
	}
	return ""
}

func cursorRefreshSeed(p *Provider) string {
	if p == nil {
		return ""
	}
	if refresh := strings.TrimSpace(p.OAuthRefreshToken); refresh != "" {
		return refresh
	}
	return cursorSessionToken(p)
}

func cursorSessionNeedsRefresh(p *Provider, now time.Time) bool {
	tok := cursorSessionToken(p)
	if tok == "" {
		return true
	}
	exp, ok := p.oauthExpiresAt()
	if !ok {
		exp = cursorauth.AccessTokenExpiry(tok)
	}
	return now.Add(3 * time.Minute).After(exp)
}

func resolveCursorSessionBearer(ctx context.Context, r *Root, p *Provider) (string, error) {
	if p != nil && p.SecretProblem != "" {
		return "", fmt.Errorf("%s: %s", p.Name, p.SecretProblem)
	}
	if bearer, ok := relayBearer(p); ok {
		return bearer, nil
	}
	now := time.Now()
	stored := cursorSessionToken(p)
	// Cursor Sub owns its OAuth session. A local Cursor installation must not
	// supply credentials implicitly for the subscription provider.
	var desktop string
	if p != nil && !p.IsCursorSub() {
		desktop = cursorauth.DesktopAccessToken()
	}
	tok := stored
	if tok == "" {
		tok = desktop
	}
	if stored != "" && !cursorSessionNeedsRefresh(p, now) {
		return stored, nil
	}
	if stored == "" && desktop != "" {
		return desktop, nil
	}
	seed := cursorRefreshSeed(p)
	if seed == "" {
		logging.Log(logging.ERROR_LOG_LEVEL, "Cursor OAuth refresh token missing", logging.LogOptions{Params: map[string]any{"provider": p.Name}})
		return "", missingSignIn(p)
	}
	if err := vaultUsable(ctx); err != nil {
		return "", fmt.Errorf("%s: %w", p.Name, vaultUnavailable(err))
	}
	tokens, err := cursorauth.Refresh(ctx, seed)
	if err != nil {
		if tok != "" {
			logging.Log(logging.WARNING_LOG_LEVEL, "Cursor OAuth token refresh failed; using stored session", logging.LogOptions{Params: map[string]any{"provider": p.Name, "err": err.Error()}})
			return tok, nil
		}
		logging.Log(logging.ERROR_LOG_LEVEL, "Cursor OAuth token refresh failed", logging.LogOptions{Params: map[string]any{"provider": p.Name, "err": err.Error()}})
		return "", fmt.Errorf("Cursor token refresh: %w", err)
	}
	if err := UpdateCursorCredentials(r, p, func(target *Provider) { ApplyCursorOAuthTokens(target, tokens) }); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "save config after Cursor OAuth refresh failed", logging.LogOptions{Params: map[string]any{"provider": p.Name, "err": err.Error()}})
		return "", err
	}
	return tokens.AccessToken, nil
}

func UpdateCursorCredentials(root *Root, provider *Provider, apply func(*Provider)) error {
	kind := provider.EffectiveAuthKind()
	apply(provider)
	if root == nil {
		return nil
	}
	if target := ProviderByName(root, provider.Name); target != nil && target != provider {
		apply(target)
	}
	path, err := paths.ConfigPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Save(root)
	}
	_, err = updateConfig(func(latest *Root) error {
		if target := ProviderByName(latest, provider.Name); target != nil && target.EffectiveAuthKind() == kind {
			apply(target)
		}
		return nil
	})
	return err
}

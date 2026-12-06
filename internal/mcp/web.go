package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

var remoteLinkPattern = regexp.MustCompile(`(?i)(?:(?:https?|wss?|hxxps?)://|www\.)[^\s<>"'\x60\\]+`)

func approveRemoteRequest(req *http.Request, policy context.Context, trusted bool) error {
	cfg, err := config.LoadOptional()
	if err != nil {
		return err
	}
	if blocked, rule := webaccess.DomainBlocked(req.URL.Hostname(), config.EffectiveWebFetchBlockedDomains(cfg)); blocked {
		return fmt.Errorf("MCP domain blocked (%s): %s", rule, req.URL.Host)
	}
	if err := policy.Err(); err != nil {
		return err
	}
	if trusted {
		return req.Context().Err()
	}
	ctx, cancel := context.WithCancel(webaccess.InheritPolicy(req.Context(), policy))
	defer cancel()
	stop := context.AfterFunc(policy, cancel)
	defer stop()
	check := webaccess.Request{URL: req.URL.String(), Method: req.Method}
	if prev := req.Response; prev != nil && prev.Request != nil {
		check.Redirects = []webaccess.Redirect{{From: prev.Request.URL.String(), To: req.URL.String(), Status: prev.StatusCode}}
	}
	return webaccess.Check(ctx, check)
}

func approveRemoteArguments(ctx context.Context, args map[string]any) error {
	if !webaccess.Managed(ctx) || len(args) == 0 {
		return nil
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	seen := map[string]struct{}{}
	for _, match := range remoteLinkPattern.FindAll(raw, -1) {
		link, ok := normalizeRemoteLink(string(match))
		if !ok {
			continue
		}
		if _, dup := seen[link]; dup {
			continue
		}
		seen[link] = struct{}{}
		if err := webaccess.Check(ctx, webaccess.Request{URL: link}); err != nil {
			return err
		}
	}
	return nil
}

func normalizeRemoteLink(raw string) (string, bool) {
	s := strings.TrimRight(raw, ".,;:!?")
	s = strings.NewReplacer("[.]", ".", "(.)", ".", "{.}", ".").Replace(s)
	switch {
	case len(s) >= 8 && strings.EqualFold(s[:8], "hxxps://"):
		s = "https://" + s[8:]
	case len(s) >= 7 && strings.EqualFold(s[:7], "hxxp://"):
		s = "http://" + s[7:]
	case len(s) >= 4 && strings.EqualFold(s[:4], "www."):
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "ws", "wss":
		return s, true
	default:
		return "", false
	}
}

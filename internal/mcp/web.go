package mcp

import (
	"context"
	"fmt"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func approveRemoteRequest(req *http.Request, policy context.Context) error {
	cfg, err := config.LoadOptional()
	if err != nil {
		return err
	}
	if blocked, rule := webaccess.DomainBlocked(req.URL.Hostname(), config.EffectiveWebFetchBlockedDomains(cfg)); blocked {
		return fmt.Errorf("MCP domain blocked (%s): %s", rule, req.URL.Host)
	}
	ctx, cancel := context.WithCancel(webaccess.InheritPolicy(req.Context(), policy))
	defer cancel()
	stop := context.AfterFunc(policy, cancel)
	defer stop()
	if err := policy.Err(); err != nil {
		return err
	}
	check := webaccess.Request{URL: req.URL.String(), Method: req.Method}
	if prev := req.Response; prev != nil && prev.Request != nil {
		check.Redirects = []webaccess.Redirect{{From: prev.Request.URL.String(), To: req.URL.String(), Status: prev.StatusCode}}
	}
	return webaccess.Check(ctx, check)
}

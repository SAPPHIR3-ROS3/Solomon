package search

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func doSearchRequest(req *http.Request) (*http.Response, error) {
	if !webaccess.Managed(req.Context()) {
		return networkhttp.DefaultClient.Do(req)
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		return nil, err
	}
	blocked := config.EffectiveWebFetchBlockedDomains(cfg)
	approve := func(next *http.Request, via []*http.Request) error {
		if len(via) >= config.EffectiveWebFetchMaxRedirects(cfg) {
			return fmt.Errorf("search redirect limit reached")
		}
		if denied, rule := webaccess.DomainBlocked(next.URL.Hostname(), blocked); denied {
			return fmt.Errorf("search domain blocked (%s): %s", rule, next.URL.Host)
		}
		approval := webaccess.ForRequest(next, via)
		// Scope search approvals to the endpoint without storing query text or API keys.
		approval.URL = searchApprovalURL(approval.URL)
		for i := range approval.Redirects {
			approval.Redirects[i].From = searchApprovalURL(approval.Redirects[i].From)
			approval.Redirects[i].To = searchApprovalURL(approval.Redirects[i].To)
		}
		return webaccess.Check(next.Context(), approval)
	}
	if err := approve(req, nil); err != nil {
		return nil, err
	}
	client := *networkhttp.DefaultClient
	client.CheckRedirect = approve
	return client.Do(webaccess.TrackRedirects(req))
}

func searchApprovalURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parsed.RawQuery, parsed.ForceQuery = "", false
	parsed.User = nil
	return parsed.String()
}

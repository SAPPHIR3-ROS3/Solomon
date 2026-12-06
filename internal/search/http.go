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
	if denied, rule := webaccess.DomainBlocked(req.URL.Hostname(), blocked); denied {
		return nil, fmt.Errorf("search domain blocked (%s): %s", rule, req.URL.Host)
	}
	client := *networkhttp.DefaultClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= config.EffectiveWebFetchMaxRedirects(cfg) {
			return fmt.Errorf("search redirect limit reached")
		}
		if denied, rule := webaccess.DomainBlocked(next.URL.Hostname(), blocked); denied {
			return fmt.Errorf("search redirect domain blocked (%s): %s", rule, next.URL.Host)
		}
		approval := webaccess.ForRequest(next, via)
		approval.OneTime = true
		approval.URL = searchRedirectDisplayURL(approval.URL)
		for i := range approval.Redirects {
			approval.Redirects[i].From = searchRedirectDisplayURL(approval.Redirects[i].From)
			approval.Redirects[i].To = searchRedirectDisplayURL(approval.Redirects[i].To)
		}
		return webaccess.Check(next.Context(), approval)
	}
	return client.Do(webaccess.TrackRedirects(req))
}

func searchRedirectDisplayURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	parsed.RawQuery, parsed.ForceQuery = "", false
	parsed.User = nil
	return parsed.String()
}

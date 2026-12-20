package research

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

const (
	hostDelay    = time.Second
	maxHostDelay = 10 * time.Second
)

type hostPolicy struct {
	fetch  func(context.Context, string, *config.Root) (*webfetch.RobotsRules, error)
	robots map[string]*webfetch.RobotsRules
	last   map[string]time.Time
}

func directFetch(ctx context.Context, cfg *config.Root) bool {
	if webaccess.Managed(ctx) {
		return true
	}
	return cfg == nil || !strings.EqualFold(cfg.EffectiveWebSearchEngine(), search.InternalEngineName)
}

// politeFetch reports whether robots.txt lets the page be crawled and waits for the host delay first.
func (e *Engine) politeFetch(ctx context.Context, pageURL string) bool {
	if !directFetch(ctx, e.cfg.Cfg) {
		return true
	}
	u, err := url.Parse(pageURL)
	if err != nil || u.Host == "" {
		return true
	}
	host := strings.ToLower(u.Host)
	if e.hosts.robots == nil {
		e.hosts.robots = map[string]*webfetch.RobotsRules{}
		e.hosts.last = map[string]time.Time{}
	}
	rules, known := e.hosts.robots[host]
	if !known && (!webaccess.Managed(ctx) || webaccess.Open(ctx)) {
		fetch := e.hosts.fetch
		if fetch == nil {
			fetch = webfetch.FetchRobots
		}
		rules, _ = fetch(ctx, pageURL, e.cfg.Cfg)
		e.hosts.robots[host] = rules
	}
	if !rules.Allowed(pageURL) {
		return false
	}
	delay := hostDelay
	if rules != nil && rules.CrawlDelay > delay {
		delay = min(rules.CrawlDelay, maxHostDelay)
	}
	if last, ok := e.hosts.last[host]; ok {
		if wait := time.Until(last.Add(delay)); wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}
	e.hosts.last[host] = time.Now()
	return true
}

package webfetch

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

const (
	robotsMaxBytes = 512 * 1024
	robotsTimeout  = 10 * time.Second
	robotsAgent    = "solomon"
)

type RobotsRules struct {
	rules      []robotsRule
	CrawlDelay time.Duration
}

type robotsRule struct {
	allow   bool
	pattern string
}

type robotsGroup struct {
	agents []string
	rules  []robotsRule
	delay  time.Duration
}

func (r *RobotsRules) Allowed(rawURL string) bool {
	if r == nil {
		return true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	best, allowed := -1, true
	for _, rule := range r.rules {
		if rule.pattern == "" || !robotsMatch(rule.pattern, path) {
			continue
		}
		n := len(rule.pattern)
		if n > best || n == best && rule.allow {
			best, allowed = n, rule.allow
		}
	}
	return allowed
}

func robotsMatch(pattern, path string) bool {
	expr := "^" + strings.ReplaceAll(regexp.QuoteMeta(strings.TrimSuffix(pattern, "$")), `\*`, ".*")
	if strings.HasSuffix(pattern, "$") {
		expr += "$"
	}
	re, err := regexp.Compile(expr)
	return err == nil && re.MatchString(path)
}

func ParseRobots(body string) *RobotsRules {
	var groups []*robotsGroup
	var current *robotsGroup
	collecting := false
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := scanner.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if !collecting {
				current = &robotsGroup{}
				groups = append(groups, current)
				collecting = true
			}
			current.agents = append(current.agents, strings.ToLower(value))
		case "allow", "disallow":
			collecting = false
			if current != nil {
				current.rules = append(current.rules, robotsRule{allow: key == "allow", pattern: value})
			}
		case "crawl-delay":
			collecting = false
			if current != nil {
				if secs, err := strconv.ParseFloat(value, 64); err == nil && secs > 0 {
					current.delay = time.Duration(secs * float64(time.Second))
				}
			}
		}
	}
	return selectRobotsGroups(groups)
}

func selectRobotsGroups(groups []*robotsGroup) *RobotsRules {
	out := &RobotsRules{}
	for _, wanted := range []func(string) bool{
		func(agent string) bool { return agent != "*" && strings.Contains(robotsAgent, agent) },
		func(agent string) bool { return agent == "*" },
	} {
		matched := false
		for _, group := range groups {
			for _, agent := range group.agents {
				if agent != "" && wanted(agent) {
					out.rules = append(out.rules, group.rules...)
					out.CrawlDelay = max(out.CrawlDelay, group.delay)
					matched = true
					break
				}
			}
		}
		if matched {
			return out
		}
	}
	return out
}

func FetchRobots(ctx context.Context, rawURL string, cfg *config.Root) (*RobotsRules, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid url")
	}
	robotsURL := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/robots.txt"}).String()
	ctx, cancel := context.WithTimeout(ctx, robotsTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", effectiveUserAgent(cfg))
	req.Header.Set("Accept", "text/plain,*/*;q=0.1")
	resp, err := sharedHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		body, err := io.ReadAll(io.LimitReader(resp.Body, robotsMaxBytes))
		if err != nil {
			return nil, err
		}
		return ParseRobots(string(body)), nil
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		return &RobotsRules{}, nil
	default:
		return nil, fmt.Errorf("robots.txt HTTP %d", resp.StatusCode)
	}
}

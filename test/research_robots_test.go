package test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

func TestRobotsRulesFollowLongestMatch(t *testing.T) {
	rules := webfetch.ParseRobots(`
User-agent: Googlebot
Disallow: /

User-agent: *
Disallow: /private
Allow: /private/open
Disallow: /*.pdf$
Crawl-delay: 2.5
`)
	for path, want := range map[string]bool{
		"/":                  true,
		"/private":           false,
		"/private/x":         false,
		"/private/open/page": true,
		"/docs/file.pdf":     false,
		"/docs/file.pdf?x=1": true,
		"/docs/file.html":    true,
	} {
		if got := rules.Allowed("https://site.example" + path); got != want {
			t.Errorf("Allowed(%s) = %v, want %v", path, got, want)
		}
	}
	if rules.CrawlDelay != 2500*time.Millisecond {
		t.Fatalf("crawl delay = %v", rules.CrawlDelay)
	}
	if !webfetch.ParseRobots("User-agent: *\nDisallow:\n").Allowed("https://site.example/a") {
		t.Fatal("empty disallow must allow everything")
	}
	if webfetch.ParseRobots("User-agent: solomon\nDisallow: /\n\nUser-agent: *\nAllow: /\n").Allowed("https://site.example/a") {
		t.Fatal("specific agent group must win over the wildcard group")
	}
}

func TestFetchRobotsTreatsMissingFileAsAllowAll(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	rules, err := webfetch.FetchRobots(context.Background(), server.URL+"/page", nil)
	if err != nil || !rules.Allowed(server.URL+"/page") {
		t.Fatalf("rules = %+v, err = %v", rules, err)
	}
}

func TestFetchRobotsReadsRules(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /private\n"))
		}
	}))
	defer server.Close()
	rules, err := webfetch.FetchRobots(context.Background(), server.URL+"/private/a", nil)
	if err != nil || rules.Allowed(server.URL+"/private/a") || !rules.Allowed(server.URL+"/public") {
		t.Fatalf("rules = %+v, err = %v", rules, err)
	}
}

func TestResearchSkipsPagesDisallowedByRobots(t *testing.T) {
	got := research.PoliteFetchForTest(context.Background(), "User-agent: *\nDisallow: /private\n", []string{
		"https://site.example/private/a",
		"https://other.example/private/a",
		"https://site.example/public/b",
	})
	if got[0] || got[1] || !got[2] {
		t.Fatalf("allowed = %v", got)
	}
}

func TestResearchWaitsBetweenRequestsToSameHost(t *testing.T) {
	start := time.Now()
	research.PoliteFetchForTest(context.Background(), "", []string{"https://site.example/a", "https://other.example/a"})
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("different hosts waited %v", elapsed)
	}
	start = time.Now()
	research.PoliteFetchForTest(context.Background(), "", []string{"https://site.example/a", "https://site.example/b"})
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("same host waited only %v", elapsed)
	}
}

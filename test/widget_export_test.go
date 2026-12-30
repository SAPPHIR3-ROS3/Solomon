package test

import (
	"html"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/widgets"
)

func exportedPage(t *testing.T, title, source, page string) (string, string) {
	t.Helper()
	item := widgets.Item{Name: "page.html", File: "page.html", MIME: "text/html", Source: source}
	_, data := widgets.ExportItem(widgets.Widget{Title: title}, item, []byte(page))
	outer, rest, found := strings.Cut(string(data), "srcdoc=\"")
	inner, _, closed := strings.Cut(rest, "\"")
	if !found || !closed {
		t.Fatalf("the page is not in a frame: %.300s", data)
	}
	return outer, html.UnescapeString(inner)
}

func TestExportedPagesHaveNoNetwork(t *testing.T) {
	for _, source := range []string{"", "mockup.html"} {
		outer, inner := exportedPage(t, "A \"<b>\" & more", source, "<h1 title=\"a &amp; b\">Hi</h1>")
		for _, want := range []string{"default-src 'none'", "frame-src 'none'", "sandbox=\"allow-scripts allow-forms\"", "<title>A &#34;&lt;b&gt;&#34; &amp; more</title>"} {
			if !strings.Contains(outer, want) {
				t.Errorf("source %q: the frame lacks %q", source, want)
			}
		}
		for _, want := range []string{"default-src 'none'", "require-trusted-types-for 'script'", "RTC", "--color-accent", "A saved page has no network access"} {
			if !strings.Contains(inner, want) {
				t.Errorf("source %q: the page lacks %q", source, want)
			}
		}
		if !strings.HasSuffix(inner, "<h1 title=\"a &amp; b\">Hi</h1>") {
			t.Errorf("source %q: the page changed: %q", source, inner[max(0, len(inner)-80):])
		}
		if strings.Contains(outer+inner, "{{") {
			t.Errorf("source %q: a placeholder is left", source)
		}
	}
}

func TestExportedPagesDropFramesAndLinks(t *testing.T) {
	for page, want := range map[string]string{
		"<link rel=preconnect href=x>":           "<x-link rel=preconnect href=x>",
		"<IFRAME/srcdoc=x></IFRAME>":             "<x-IFRAME/srcdoc=x></x-IFRAME>",
		"<svg:iframe>":                           "<svg:x-iframe>",
		"<frame\nsrc=x><link>":                   "<x-frame\nsrc=x><x-link>",
		"<linearGradient id=g>":                  "<linearGradient id=g>",
		"<template shadowRootMode=closed>":       "<template shadowrootmode=open x-mode=closed>",
		"<p>{{guard}} {{policy}} {{bridge}}</p>": "<p>{{guard}} {{policy}} {{bridge}}</p>",
	} {
		if _, inner := exportedPage(t, "", "", page); !strings.HasSuffix(inner, "</script>"+want) {
			t.Errorf("%q became %q", page, inner[max(0, len(inner)-120):])
		}
	}
}

package test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/termcolor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
)

func TestFormatToolDisplayLines_httpRequestShowsMethodAndURLOnly(t *testing.T) {
	args := json.RawMessage(`{"intent":"x","url":"https://api.example.com/v1","method":"post","headers":{"Authorization":"secret"},"body":"{\"a\":1}"}`)
	lines := tooling.FormatToolDisplayLines("httpRequest", args)
	if len(lines) != 1 {
		t.Fatalf("lines = %d", len(lines))
	}
	got := termcolor.Plain(lines[0])
	if !strings.Contains(got, "httpRequest POST https://api.example.com/v1") {
		t.Fatalf("got %q", got)
	}
	for _, leak := range []string{"secret", "headers", "{"} {
		if strings.Contains(got, leak) {
			t.Fatalf("display leaks %q: %q", leak, got)
		}
	}
}

func TestFormatToolDisplayLines_cloakBrowserShowsToolAndURL(t *testing.T) {
	args := json.RawMessage(`{"intent":"x","tool":"navigate","args":{"url":"https://example.com","waitUntil":"load"}}`)
	got := termcolor.Plain(tooling.FormatToolDisplayLines("cloakBrowser", args)[0])
	if !strings.Contains(got, "cloakBrowser navigate https://example.com") || strings.Contains(got, "waitUntil") {
		t.Fatalf("got %q", got)
	}
}

package test

import (
	"strings"
	"testing"

	researchhtml "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research/html"
)

func TestHTMLRenderContainsTLDR(t *testing.T) {
	t.Parallel()
	md := "# Main Report\n\n## Section\n\nDetailed analysis here.\n\n## TL;DR\n\nExecutive summary at the end."
	out, err := researchhtml.Render(researchhtml.Input{
		Title:    "Test",
		Question: "Test question?",
		Markdown: md,
		Findings: []researchhtml.Source{{URL: "https://example.com", Title: "Example"}},
		Stats:    researchhtml.Stats{Rounds: 2, URLs: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<!DOCTYPE html>") {
		t.Fatal("missing doctype")
	}
	if !strings.Contains(out, "TL;DR") {
		t.Fatal("missing TLDR in html")
	}
	if !strings.Contains(out, "prefers-color-scheme") {
		t.Fatal("missing theme css")
	}
	if !strings.Contains(out, "<style>\n:root {") {
		t.Fatal("css must be inside style tag")
	}
	if !strings.Contains(out, "<title>Main Report</title>") || strings.Count(out, "Main Report") != 2 {
		t.Fatal("report heading must become the page title without repeating in the body")
	}
	if strings.Contains(out, "<title>\n:root") {
		t.Fatal("css leaked into title tag")
	}
	if !strings.Contains(out, "https://example.com") {
		t.Fatal("missing source link")
	}
	if !strings.Contains(out, "scrollbar-width: none") || !strings.Contains(out, "::-webkit-scrollbar") {
		t.Fatal("scrollbar should be visually hidden in every supported engine")
	}
	if strings.Contains(out, "solomon-report-scroll-fade") {
		t.Fatal("report should not render fixed scroll overlays that can obscure text")
	}
}

func TestHasTLDRSection(t *testing.T) {
	t.Parallel()
	if !researchhtml.HasTLDRSection("## TL;DR\n\nfoo") {
		t.Fatal("expected tldr section")
	}
}

func TestHTMLRenderPolish(t *testing.T) {
	t.Parallel()
	md := "# Report\n\n## One `code`\n\nSee [a](https://www.alpha.example/x) and [a again](https://www.alpha.example/x).\n\n## Two\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n### Detail\n\ntext\n\n## TL;DR\n\nShort."
	out, err := researchhtml.Render(researchhtml.Input{
		Title:    "Fallback",
		Question: "q?",
		Markdown: md,
		Findings: []researchhtml.Source{{URL: "https://www.alpha.example/x", Title: "Alpha"}, {URL: "https://beta.example/y"}},
		Stats:    researchhtml.Stats{DurationSecs: 501},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<a href="#one-code">One code</a>`,
		`class="toc-l3"`,
		`<div class="table-wrap"><table>`,
		`<section class="tldr"><h2 id="tldr">`,
		`<a href="https://www.alpha.example/x" target="_blank" rel="noopener noreferrer">a</a>`,
		`<li id="source-1">`,
		`<span class="domain">alpha.example</span>`,
		`cited 2×`,
		`Duration: 8m 21s`,
		`@media print`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Count(out, `class="cited"`) != 1 {
		t.Error("uncited sources must not show a citation count")
	}
	short, _ := researchhtml.Render(researchhtml.Input{Markdown: "## Only\n\ntext"})
	if strings.Contains(short, `class="toc"`) {
		t.Error("short reports must not render a table of contents")
	}
}

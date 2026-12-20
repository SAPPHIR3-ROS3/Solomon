package html

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldhtml "github.com/yuin/goldmark/renderer/html"
)

type Source struct {
	URL   string
	Title string
}

type Stats struct {
	Usage        string
	DurationSecs float64
	Rounds       int
	Queries      int
	URLs         int
	Findings     int
	SearchEngine string
	Model        string
}

type Input struct {
	Title    string
	Question string
	Markdown string
	Findings []Source
	Stats    Stats
}

var mdRenderer = goldmark.New(
	goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(goldhtml.WithUnsafe()),
)

func Render(in Input) (string, error) {
	bodyHTML, err := markdownToHTML(in.Markdown)
	if err != nil {
		return "", err
	}
	title, bodyHTML := splitLeadTitle(bodyHTML)
	if title == "" {
		title = strings.TrimSpace(in.Title)
	}
	if title == "" {
		title = strings.TrimSpace(in.Question)
	}
	if title == "" {
		title = "Research Report"
	}
	toc := buildTOC(bodyHTML)
	sources := renderSources(in.Findings, citationCounts(bodyHTML))
	bodyHTML = decorateBody(bodyHTML)
	stats := renderStats(in.Stats)
	date := time.Now().UTC().Format("January 2, 2006")
	return fmt.Sprintf(pageTemplate,
		html.EscapeString(title),
		css(),
		html.EscapeString(title),
		html.EscapeString(in.Question),
		date,
		toc,
		bodyHTML,
		sources,
		stats,
	), nil
}

func markdownToHTML(md string) (string, error) {
	var buf bytes.Buffer
	if err := mdRenderer.Convert([]byte(md), &buf); err != nil {
		return "", err
	}
	return sanitizeHTML(buf.String()), nil
}

func renderSources(sources []Source, cited map[string]int) string {
	if len(sources) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<section class="sources"><details open><summary>Sources (` + fmt.Sprint(len(sources)) + `)</summary><ol>`)
	for i, s := range sources {
		title := strings.TrimSpace(s.Title)
		if title == "" {
			title = s.URL
		}
		b.WriteString(fmt.Sprintf(`<li id="source-%d">`, i+1))
		location, err := url.Parse(s.URL)
		if err != nil || (location.Scheme != "https" && location.Scheme != "http") {
			b.WriteString(html.EscapeString(title) + " <code>" + html.EscapeString(s.URL) + "</code></li>")
			continue
		}
		b.WriteString(`<a href="` + html.EscapeString(s.URL) + `" target="_blank" rel="noopener noreferrer">` + html.EscapeString(title) + `</a>`)
		b.WriteString(` <span class="domain">` + html.EscapeString(strings.TrimPrefix(location.Hostname(), "www.")) + `</span>`)
		if n := cited[s.URL]; n > 0 {
			b.WriteString(fmt.Sprintf(` <span class="cited">cited %d×</span>`, n))
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ol></details></section>`)
	return b.String()
}

func renderStats(s Stats) string {
	parts := []string{}
	if s.DurationSecs > 0 {
		parts = append(parts, "Duration: "+formatDuration(s.DurationSecs))
	}
	if s.Rounds > 0 {
		parts = append(parts, fmt.Sprintf("Rounds: %d", s.Rounds))
	}
	if s.Queries > 0 {
		parts = append(parts, fmt.Sprintf("Queries: %d", s.Queries))
	}
	if s.URLs > 0 {
		parts = append(parts, fmt.Sprintf("URLs: %d", s.URLs))
	}
	if s.Findings > 0 {
		parts = append(parts, fmt.Sprintf("Findings: %d", s.Findings))
	}
	if s.SearchEngine != "" {
		parts = append(parts, "Search: "+html.EscapeString(s.SearchEngine))
	}
	if s.Model != "" {
		parts = append(parts, "Model: "+html.EscapeString(s.Model))
	}
	if s.Usage != "" {
		parts = append(parts, html.EscapeString(s.Usage))
	}
	if len(parts) == 0 {
		return ""
	}
	return `<footer class="stats"><p>` + strings.Join(parts, " · ") + `</p></footer>`
}

func formatDuration(secs float64) string {
	d := time.Duration(secs * float64(time.Second)).Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", secs)
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
}

const pageTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>%s</style>
</head>
<body>
<header class="hero">
<h1>%s</h1>
<p class="question">%s</p>
<p class="date"><time>%s</time></p>
</header>
<main>
%s
<article class="report">%s</article>
%s
%s
</main>
</body>
</html>`

package html

import (
	"regexp"
	"strings"
)

var scriptRe = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
var onEventRe = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
var jsURLRe = regexp.MustCompile(`(?i)javascript:`)

func sanitizeHTML(s string) string {
	s = scriptRe.ReplaceAllString(s, "")
	s = onEventRe.ReplaceAllString(s, "")
	s = jsURLRe.ReplaceAllString(s, "")
	return s
}

func css() string {
	return `
:root { --bg: #fafafa; --fg: #1a1a1a; --muted: #5f6368; --accent: #2563eb; --card: #fff; --border: #e5e7eb; --sans: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
@media (prefers-color-scheme: dark) {
  :root { --bg: #0f1117; --fg: #e8eaed; --muted: #9aa0a6; --accent: #8ab4f8; --card: #1a1d27; --border: #2d3139; }
}
* { box-sizing: border-box; }
body { margin: 0; font-family: Georgia, "Times New Roman", serif; font-size: 1.05rem; background: var(--bg); color: var(--fg); line-height: 1.7; overflow-wrap: break-word; }
h1, h2, h3, h4, .toc, .sources, .stats, .date, th { font-family: var(--sans); }
.hero { padding: 2.5rem 1.5rem 1.5rem; max-width: 52rem; margin: 0 auto; border-bottom: 1px solid var(--border); }
.hero h1 { margin: 0 0 .5rem; font-size: 1.9rem; line-height: 1.25; letter-spacing: -.01em; }
.question { color: var(--muted); font-style: italic; margin: .25rem 0; }
.date { color: var(--muted); font-size: .85rem; margin: .5rem 0 0; }
main { max-width: 52rem; margin: 0 auto; padding: 1.5rem; }
.toc { background: var(--card); border: 1px solid var(--border); border-radius: 8px; padding: 1rem 1.25rem; margin-bottom: 2rem; font-size: .92rem; }
.toc h2 { margin: 0 0 .6rem; font-size: .8rem; text-transform: uppercase; letter-spacing: .06em; color: var(--muted); }
.toc ul { list-style: none; padding: 0; margin: 0; }
.toc li { margin: .3rem 0; }
.toc-l3 { padding-left: 1.1rem; font-size: .88rem; }
.toc a { color: var(--accent); text-decoration: none; }
.toc a:hover { text-decoration: underline; }
.report h2 { margin-top: 2.25rem; padding-bottom: .3rem; border-bottom: 1px solid var(--border); font-size: 1.4rem; }
.report h3 { margin-top: 1.75rem; font-size: 1.15rem; }
.report h4 { margin-top: 1.5rem; font-size: 1rem; }
.report h2, .report h3, .report h4 { scroll-margin-top: 1rem; line-height: 1.3; }
.report p, .report ul, .report ol { margin: 1rem 0; }
.report li { margin: .35rem 0; }
.report a { color: var(--accent); text-decoration-thickness: 1px; text-underline-offset: 2px; }
.report img { max-width: 100%; height: auto; }
.report hr { border: 0; border-top: 1px solid var(--border); margin: 2rem 0; }
.table-wrap { overflow-x: auto; margin: 1.25rem 0; border: 1px solid var(--border); border-radius: 8px; }
.report table { border-collapse: collapse; width: 100%; font-size: .92rem; }
.report th, .report td { border-bottom: 1px solid var(--border); padding: .55rem .75rem; text-align: left; vertical-align: top; }
.report th { background: var(--card); font-weight: 600; }
.report tr:last-child td { border-bottom: 0; }
.report blockquote { border-left: 3px solid var(--accent); margin: 1rem 0; padding: .25rem 1rem; color: var(--muted); }
.report code { font-size: .88em; background: var(--card); border: 1px solid var(--border); border-radius: 4px; padding: .05em .3em; }
.report pre { background: var(--card); border: 1px solid var(--border); padding: 1rem; overflow-x: auto; border-radius: 6px; }
.report pre code { border: 0; padding: 0; background: none; }
.tldr { margin-top: 2.5rem; padding: .25rem 1.25rem; background: var(--card); border: 1px solid var(--border); border-left: 4px solid var(--accent); border-radius: 0 8px 8px 0; }
.tldr h2 { border-bottom: 0; margin-top: 1rem; }
.sources { margin-top: 2.5rem; padding-top: 1rem; border-top: 1px solid var(--border); font-size: .9rem; }
.sources summary { cursor: pointer; font-weight: 600; }
.sources ol { padding-left: 1.5rem; }
.sources li { margin: .45rem 0; }
.sources a { color: var(--accent); }
.domain { color: var(--muted); font-size: .85em; }
.cited { color: var(--muted); font-size: .78em; border: 1px solid var(--border); border-radius: 999px; padding: 0 .45em; white-space: nowrap; }
.stats { margin-top: 2rem; color: var(--muted); font-size: .82rem; }
html, body { scrollbar-width: none; }
html::-webkit-scrollbar, body::-webkit-scrollbar { display: none; }
@media (max-width: 40rem) {
  body { font-size: 1rem; }
  .hero { padding: 1.75rem 1rem 1rem; }
  .hero h1 { font-size: 1.5rem; }
  main { padding: 1rem; }
}
@media print {
  :root { --bg: #fff; --fg: #000; --card: #fff; --accent: #1a1a1a; }
  .toc { display: none; }
  .sources details > * { display: block; }
  .report a[href^="http"]::after { content: " (" attr(href) ")"; font-size: .8em; color: #555; }
  .report h2, .report h3 { break-after: avoid; }
  .table-wrap, pre, blockquote { break-inside: avoid; }
}
`
}

func HasTLDRSection(md string) bool {
	return strings.Contains(strings.ToLower(md), "## tl;dr")
}

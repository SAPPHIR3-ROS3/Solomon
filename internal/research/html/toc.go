package html

import (
	"html"
	"regexp"
	"strings"
)

var (
	headingRe = regexp.MustCompile(`(?s)<h([23]) id="([^"]+)">(.*?)</h[23]>`)
	tagRe     = regexp.MustCompile(`<[^>]+>`)
	anchorRe  = regexp.MustCompile(`<a href="(https?://[^"]+)"`)
	tableRe   = regexp.MustCompile(`(?s)<table>.*?</table>`)
	tldrRe    = regexp.MustCompile(`<h2 id="tldr">`)
	leadH1Re  = regexp.MustCompile(`(?s)^\s*<h1[^>]*>(.*?)</h1>\s*`)
)

func splitLeadTitle(body string) (string, string) {
	m := leadH1Re.FindStringSubmatchIndex(body)
	if m == nil {
		return "", body
	}
	title := strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(body[m[2]:m[3]], "")))
	if title == "" {
		return "", body
	}
	return title, body[m[1]:]
}

const minTOCHeadings = 3

func buildTOC(body string) string {
	matches := headingRe.FindAllStringSubmatch(body, -1)
	if len(matches) < minTOCHeadings {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<nav class="toc" aria-label="Contents"><h2>Contents</h2><ul>`)
	for _, m := range matches {
		text := strings.TrimSpace(tagRe.ReplaceAllString(m[3], ""))
		if text == "" {
			continue
		}
		b.WriteString(`<li class="toc-l` + m[1] + `"><a href="#` + html.EscapeString(m[2]) + `">` + text + `</a></li>`)
	}
	b.WriteString(`</ul></nav>`)
	return b.String()
}

func decorateBody(body string) string {
	body = anchorRe.ReplaceAllString(body, `<a href="$1" target="_blank" rel="noopener noreferrer"`)
	body = tableRe.ReplaceAllStringFunc(body, func(table string) string {
		return `<div class="table-wrap">` + table + `</div>`
	})
	if loc := tldrRe.FindStringIndex(body); loc != nil {
		body = body[:loc[0]] + `<section class="tldr">` + body[loc[0]:] + `</section>`
	}
	return body
}

func citationCounts(body string) map[string]int {
	counts := map[string]int{}
	for _, m := range anchorRe.FindAllStringSubmatch(body, -1) {
		counts[html.UnescapeString(m[1])]++
	}
	return counts
}

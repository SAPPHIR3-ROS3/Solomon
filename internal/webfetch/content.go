package webfetch

import (
	"fmt"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/table"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func pageMarkdown(body, mime, pageURL string, mainContent bool) (string, error) {
	if !mainContent || !isResearchHTML(body, mime) {
		return bytesToMarkdown(body, mime)
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("parse research HTML: %w", err)
	}
	var page researchHTML
	page.scan(doc, false)
	if page.body == nil {
		return "", nil
	}

	content := page.body
	switch {
	case page.main != nil && page.mainText >= min(80, page.bodyText/2):
		content = page.main
	case page.articleCount == 1 && page.articleText >= 80 && page.articleText >= page.bodyText/2:
		content = page.article
	}

	markdown := converter.NewConverter(converter.WithPlugins(base.NewBasePlugin(), commonmark.NewCommonmarkPlugin(), table.NewTablePlugin()))
	out, err := markdown.ConvertNode(content, converter.WithDomain(pageURL))
	if err != nil {
		return "", fmt.Errorf("research HTML to Markdown: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func isResearchHTML(body, mime string) bool {
	switch {
	case strings.Contains(mime, "html"):
		return true
	case strings.HasPrefix(mime, "text/"), strings.Contains(mime, "markdown"),
		strings.Contains(mime, "json"), strings.Contains(mime, "xml"):
		return false
	default:
		return looksLikeHTMLSnippet(body)
	}
}

func startsWithHTML(body string) bool {
	tokenizer := html.NewTokenizer(strings.NewReader(strings.TrimSpace(body)))
	switch tokenizer.Next() {
	case html.DoctypeToken, html.StartTagToken, html.SelfClosingTagToken:
		return true
	default:
		return false
	}
}

type researchHTML struct {
	body, main, article             *html.Node
	bodyText, mainText, articleText int
	articleCount                    int
}

func (p *researchHTML) scan(node *html.Node, insideContent bool) int {
	if node.Type == html.TextNode {
		return len(strings.TrimSpace(node.Data))
	}
	role := strings.ToLower(htmlAttribute(node, "role"))
	isMain := node.DataAtom == atom.Main || role == "main"
	isArticle := node.DataAtom == atom.Article || role == "article"
	size := 0
	for child := node.FirstChild; child != nil; {
		next := child.NextSibling
		if discardResearchNode(child, insideContent || isMain || isArticle) {
			node.RemoveChild(child)
		} else {
			size += p.scan(child, insideContent || isMain || isArticle)
		}
		child = next
	}
	switch {
	case node.DataAtom == atom.Body:
		p.body, p.bodyText = node, size
	case isMain && size > p.mainText:
		p.main, p.mainText = node, size
	case isArticle && size > 0 && !insideContent:
		p.article = node
		p.articleText = size
		p.articleCount++
	}
	return size
}

func discardResearchNode(node *html.Node, insideContent bool) bool {
	if node.Type != html.ElementNode {
		return false
	}
	switch node.DataAtom {
	case atom.Head, atom.Script, atom.Style, atom.Template, atom.Noscript,
		atom.Iframe, atom.Svg, atom.Nav, atom.Form:
		return true
	case atom.Footer, atom.Aside:
		if !insideContent {
			return true
		}
	}
	for _, attr := range node.Attr {
		switch attr.Key {
		case "hidden":
			return true
		case "role":
			switch strings.ToLower(attr.Val) {
			case "navigation", "banner", "contentinfo", "search":
				return true
			}
		}
	}
	for _, attr := range []string{"id", "class"} {
		tokens := strings.Fields(strings.ToLower(htmlAttribute(node, attr)))
		for _, token := range tokens {
			switch strings.ReplaceAll(token, "_", "-") {
			case "cookie-banner", "cookie-consent", "cookie-notice", "cookie-popup",
				"onetrust-banner-sdk", "onetrust-consent-sdk", "gdpr-banner",
				"advertisement", "ad-banner", "ad-slot", "site-footer", "site-header", "site-navigation":
				return true
			}
		}
	}
	return false
}

func htmlAttribute(node *html.Node, name string) string {
	for _, attr := range node.Attr {
		if attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

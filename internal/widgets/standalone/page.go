// Package standalone turns an HTML widget into a file that opens on its own in a
// browser. The page runs in a closed frame, with the policy and the guard that
// it has in the chat, and it has no network access.
package standalone

import (
	_ "embed"
	"html"
	"io/fs"
	"regexp"
	"strings"

	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
)

const sources = "src/chat/widgets/"

var (
	//go:embed frame.html
	frame string
	//go:embed content.html
	content string
	//go:embed bridge.js
	bridge string

	blockedTag = regexp.MustCompile("(?i)<(/?(?:[^\\s<>/:]*:)?)(i?frame|link)([\\s/>]|$)")
	shadowMode = regexp.MustCompile("(?i)shadowrootmode")
	attribute  = strings.NewReplacer("&", "&amp;", "\"", "&quot;")
)

func source(name string) string {
	data, err := fs.ReadFile(guibundle.Sources(), sources+name)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func policy() string {
	return strings.Join(strings.FieldsFunc(source("policy.txt"), func(r rune) bool { return r == '\n' || r == '\r' }), "; ")
}

func withoutEscapes(page string) string {
	page = blockedTag.ReplaceAllString(page, "<${1}x-${2}${3}")
	return shadowMode.ReplaceAllString(page, "shadowrootmode=open x-mode")
}

func Page(title, page string) string {
	inner := strings.NewReplacer(
		"{{policy}}", policy(),
		"{{bridge}}", bridge,
		"{{guard}}", source("isolation.js"),
		"{{page}}", withoutEscapes(page),
	).Replace(strings.TrimRight(content, "\r\n"))
	return strings.NewReplacer(
		"{{policy}}", policy(),
		"{{title}}", html.EscapeString(title),
		"{{page}}", attribute.Replace(inner),
	).Replace(frame)
}

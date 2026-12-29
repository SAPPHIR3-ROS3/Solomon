// Package widgetframe serves the empty page that receives an HTML widget. The
// widget inherits the headers of this page, which are stricter than those of
// the interface.
package widgetframe

import (
	_ "embed"
	"io"
	"net/http"
)

const (
	Path = "/__solomon/widget-frame"

	connectionAllowlist = "();webrtc=block"
	contentPolicy       = "sandbox allow-scripts allow-forms"
)

//go:embed frame.html
var page string

func Handle(w http.ResponseWriter, _ *http.Request) {
	header := w.Header()
	header.Set("Connection-Allowlist", connectionAllowlist)
	header.Set("Content-Security-Policy", contentPolicy)
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	_, _ = io.WriteString(w, page)
}

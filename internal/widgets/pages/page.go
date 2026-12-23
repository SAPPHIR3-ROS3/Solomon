package pages

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
)

//go:embed assets
var assets embed.FS

func render(name, title string, spec any) (string, error) {
	data, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	var page strings.Builder
	fmt.Fprintf(&page, "<!doctype html><title>%s</title><style>", html.EscapeString(strings.TrimSpace(title)))
	for _, part := range []struct{ file, after string }{
		{"base.css", ""},
		{name + ".css", "</style><main id=\"app\"></main><script type=\"application/json\" id=\"data\">" + string(data) + "</script><script>(() => {\n"},
		{"base.js", ""},
		{name + ".js", "})();</script>"},
	} {
		content, err := assets.ReadFile("assets/" + part.file)
		if err != nil {
			return "", err
		}
		page.Write(content)
		page.WriteString(part.after)
	}
	return page.String(), nil
}

func requireText(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", field)
	}
	return nil
}

func requireCount(field string, count, minimum, maximum int) error {
	if count < minimum || count > maximum {
		return fmt.Errorf("%s needs %d to %d entries, got %d", field, minimum, maximum, count)
	}
	return nil
}

func requireOneOf(field, value string, allowed []string) error {
	for _, candidate := range allowed {
		if value == candidate {
			return nil
		}
	}
	return fmt.Errorf("%s %q is not supported: use %s", field, value, strings.Join(allowed, ", "))
}

var errRange = errors.New("max must be greater than min")

package search

import (
	"fmt"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

func extrasString(ex map[string]any, key string) (string, error) {
	if ex == nil {
		return "", fmt.Errorf("extras.%s missing", key)
	}
	raw, ok := ex[key]
	if !ok {
		return "", fmt.Errorf("extras.%s missing", key)
	}
	s, ok := raw.(string)
	if !ok {
		return "", fmt.Errorf("extras.%s must be a string", key)
	}
	return s, nil
}

func extrasOptionalString(ex map[string]any, key string) string {
	if ex == nil {
		return ""
	}
	raw, ok := ex[key]
	if !ok {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	return s
}

func ConfigExtras(cfg *config.Root, engineKey string) map[string]any {
	out := map[string]any{}
	if cfg == nil {
		return out
	}
	set := func(key, value string) {
		if s := strings.TrimSpace(value); s != "" {
			out[key] = s
		}
	}
	switch strings.ToLower(strings.TrimSpace(engineKey)) {
	case "searxng":
		set("baseURL", cfg.WebSearchBaseURL)
	case "googlepse":
		set("apiKey", cfg.WebSearchAPIKey)
		set("cx", cfg.WebSearchCX)
	case "brave", "bing":
		set("apiKey", cfg.WebSearchAPIKey)
	}
	return out
}

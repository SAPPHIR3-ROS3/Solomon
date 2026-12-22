package systemlanguage

import (
	"os"
	"strings"
)

const Fallback = "English"

func Detect() string {
	if name := firstName(preferredTags()); name != "" {
		return name
	}
	return Fallback
}

func FromEnvironment() []string {
	locale := ""
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = strings.TrimSpace(os.Getenv(key)); locale != "" {
			break
		}
	}
	if Name(locale) == "" {
		return nil
	}
	return append(strings.Split(os.Getenv("LANGUAGE"), ":"), locale)
}

func Name(tag string) string {
	tag, _, _ = strings.Cut(strings.TrimSpace(tag), ".")
	tag, _, _ = strings.Cut(tag, "@")
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
	name := names[parts[0]]
	for _, subtag := range parts[1:] {
		if variant := variants[parts[0]+"-"+subtag]; variant != "" {
			return variant
		}
	}
	return name
}

func firstName(tags []string) string {
	for _, tag := range tags {
		if name := Name(tag); name != "" {
			return name
		}
	}
	return ""
}

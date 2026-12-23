package vault

import (
	"encoding/hex"
	"regexp"
	"strings"
)

// Placeholders stand for vault values in processes that may not read the
// vault (everything but the daemon solomonh launched). Such a process keeps
// the placeholder where the secret would be; a request that carries one is
// sent through the daemon, which puts the real value in.

// PlaceholderMarker is part of every placeholder.
const PlaceholderMarker = "solomon-vault-"

// hints are public prefixes that code checks to classify a credential (a
// Claude Code OAuth token, a Cursor API key). A placeholder keeps the prefix
// of the value it stands for, so those checks give the same answer.
var hints = []string{"sk-ant-oat", "crsr_"}

var placeholderPattern = regexp.MustCompile(`(?:sk-ant-oat|crsr_)?solomon-vault-([0-9a-f]+)-end`)

// Hint returns the public prefix of value a placeholder should keep.
func Hint(value string) string {
	value = strings.TrimSpace(value)
	for _, hint := range hints {
		if strings.HasPrefix(value, hint) {
			return hint
		}
	}
	return ""
}

// Placeholder returns the placeholder for key. hint must come from Hint.
func Placeholder(key, hint string) string {
	return hint + PlaceholderMarker + hex.EncodeToString([]byte(key)) + "-end"
}

// IsPlaceholder reports whether s contains a placeholder.
func IsPlaceholder(s string) bool { return strings.Contains(s, PlaceholderMarker) }

// PlaceholderKeys returns the vault keys the placeholders in s stand for.
func PlaceholderKeys(s string) []string {
	var keys []string
	for _, match := range placeholderPattern.FindAllStringSubmatch(s, -1) {
		if key, err := hex.DecodeString(match[1]); err == nil {
			keys = append(keys, string(key))
		}
	}
	return keys
}

// ReplacePlaceholders puts values[key] in place of every placeholder in s.
// It reports false when a placeholder has no value.
func ReplacePlaceholders(s string, values map[string]string) (string, bool) {
	ok := true
	out := placeholderPattern.ReplaceAllStringFunc(s, func(match string) string {
		sub := placeholderPattern.FindStringSubmatch(match)
		key, err := hex.DecodeString(sub[1])
		value, found := values[string(key)]
		if err != nil || !found {
			ok = false
			return match
		}
		return value
	})
	return out, ok
}

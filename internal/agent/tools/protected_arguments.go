package tools

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var shellDirectoryChange = regexp.MustCompile(`(?:^|[;&|\n])\s*cd\s+(?:--\s+)?(?:"([^"\n]+)"|'([^'\n]+)'|([^\s;&|]+))\s*(?:&&|;|\n)`)

func checkProtectedCommand(root, command string, paths []string) error {
	protected := currentProtectedConfig()
	if err := protected.checkArgument(root, command); err != nil {
		return err
	}
	for _, path := range paths {
		if err := protected.check(path, false); err != nil {
			return err
		}
	}
	for _, match := range shellDirectoryChange.FindAllStringSubmatchIndex(command, -1) {
		for group := 2; group < len(match); group += 2 {
			if match[group] == -1 {
				continue
			}
			root = resolveArgumentPath(root, command[match[group]:match[group+1]])
			break
		}
		if err := protected.checkArgument(root, command[match[1]:]); err != nil {
			return err
		}
	}
	return nil
}

func checkProtectedMCPArguments(root string, raw json.RawMessage) error {
	var arguments any
	if err := json.Unmarshal(raw, &arguments); err != nil {
		return err
	}
	return currentProtectedConfig().checkArgumentValue(root, arguments)
}

func (config protectedConfig) checkArgumentValue(root string, value any) error {
	switch value := value.(type) {
	case string:
		return config.checkArgument(root, value)
	case []any:
		for _, item := range value {
			if err := config.checkArgumentValue(root, item); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, item := range value {
			if key == "intent" {
				continue
			}
			if err := config.checkArgumentValue(root, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func (config protectedConfig) checkArgument(root, value string) error {
	if len(config) == 0 {
		return nil
	}
	for _, file := range config {
		for _, path := range []string{file.path, file.location} {
			if path != "" && strings.Contains(value, path) {
				return config.denied()
			}
		}
	}
	if decoded, err := url.PathUnescape(value); err == nil {
		value = decoded
	}
	value = strings.TrimSpace(value)
	if u, err := url.Parse(value); err == nil && u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") {
		value = u.Path
	}
	if err := config.check(resolveArgumentPath(root, value), false); err != nil {
		return err
	}
	for _, path := range ShellFileChangePaths(root, value) {
		if err := config.check(path, false); err != nil {
			return err
		}
	}
	for _, word := range strings.FieldsFunc(value, func(r rune) bool {
		return strings.ContainsRune(" \t\r\n\"'<>;&|=,()[]", r)
	}) {
		if strings.HasPrefix(word, "file://") {
			word = strings.TrimPrefix(word, "file://")
			word = strings.TrimPrefix(word, "localhost")
			if !strings.HasPrefix(word, "/") {
				continue
			}
		}
		path := resolveArgumentPath(root, word)
		if err := config.check(path, false); err != nil {
			return err
		}
		if strings.ContainsAny(word, "*?[") {
			matches, _ := filepath.Glob(path)
			for _, match := range matches {
				if err := config.check(match, false); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func resolveArgumentPath(root, value string) string {
	value = os.ExpandEnv(value)
	if value == "~" || strings.HasPrefix(value, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			value = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(value, "~"), "/"))
		}
	}
	return resolveProjectPath(root, value)
}

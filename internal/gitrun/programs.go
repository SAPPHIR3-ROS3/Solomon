package gitrun

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var ErrRepositoryPrograms = errors.New("this repository runs its own hooks or filters, which Solomon runs only inside its sandbox, and the sandbox cannot run them here; use a terminal for this action")

var (
	programKeys       = regexp.MustCompile(`(?i)^(filter\..*\.(clean|smudge|process)|hook\..*|lfs\.(extension|customtransfer)\..*|lfs\..*transferagent|credential\.(.*\.)?helper|core\.(sshcommand|askpass|gitproxy))$`)
	filterKeys        = regexp.MustCompile(`(?i)^filter\..*\.(clean|smudge|process)$`)
	standardLFSFilter = regexp.MustCompile(`^git-lfs (clean -- %f|smudge -- %f|smudge --skip -- %f|filter-process|filter-process --skip)$`)
)

type setting struct{ scope, key, value string }

func settings(ctx context.Context, dir string) ([]setting, error) {
	output, err := plain(ctx, dir, "config", "--show-scope", "--includes", "--list", "-z").Output()
	if err != nil {
		return nil, fmt.Errorf("read Git configuration: %w", err)
	}
	fields := strings.Split(string(output), "\x00")
	var result []setting
	for i := 0; i+1 < len(fields); i += 2 {
		key, value, assigned := strings.Cut(fields[i+1], "\n")
		if !assigned {
			value = "true"
		}
		result = append(result, setting{fields[i], key, value})
	}
	return result, nil
}

func repositoryPrograms(all []setting) []string {
	var keys []string
	for _, item := range all {
		if item.scope != "local" && item.scope != "worktree" || item.value == "" || !programKeys.MatchString(item.key) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(item.key), "filter.") && standardLFSFilter.MatchString(item.value) {
			continue
		}
		if !slices.Contains(keys, item.key) {
			keys = append(keys, item.key)
		}
	}
	return keys
}

func withoutPrograms(keys []string) ([]string, error) {
	var overrides []string
	for _, key := range keys {
		if strings.Contains(key, "=") {
			return nil, ErrRepositoryPrograms
		}
		if hook, found := strings.CutPrefix(key, "hook."); found {
			if dot := strings.LastIndex(hook, "."); dot >= 0 {
				overrides = append(overrides, "hook."+hook[:dot]+".enabled=false")
			}
			continue
		}
		overrides = append(overrides, key+"=")
		if strings.HasPrefix(key, "filter.") {
			overrides = append(overrides, key[:strings.LastIndex(key, ".")]+".required=false")
		}
	}
	return overrides, nil
}

func requiredFilters(all []setting) []string {
	var overrides []string
	for _, item := range all {
		if !filterKeys.MatchString(item.key) || item.value == "" || strings.Contains(item.key, "=") {
			continue
		}
		override := item.key[:strings.LastIndex(item.key, ".")] + ".required=true"
		if !slices.Contains(overrides, override) {
			overrides = append(overrides, override)
		}
	}
	return overrides
}

package tools

import (
	"encoding/json"
	"fmt"
	"os"
)

func signatureTree(path string) {}

type treeArgs struct {
	Path             string `json:"path"`
	MaxDepth         *int   `json:"maxDepth"`
	MaxEntries       *int   `json:"maxEntries"`
	IncludeHidden    bool   `json:"includeHidden"`
	RespectGitignore *bool  `json:"respectGitignore"`
}

var treeDump = toolDump{"tree", "ASCII directory tree with depth and entry limits. Dirs listed before files at each level.", signatureTree}

func execTree(env *Env, raw json.RawMessage) (any, error) {
	var a treeArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	abs, err := jailedPath(env, a.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("tree: not a directory: %s", a.Path)
	}
	maxDepth := defaultTreeMaxDepth
	if a.MaxDepth != nil && *a.MaxDepth > 0 {
		maxDepth = *a.MaxDepth
	}
	maxEntries := defaultTreeMaxEntries
	if a.MaxEntries != nil && *a.MaxEntries > 0 {
		maxEntries = *a.MaxEntries
	}
	respect := true
	if a.RespectGitignore != nil {
		respect = *a.RespectGitignore
	}
	text, count, truncated, err := buildDirectoryTree(env.ProjRoot, abs, maxDepth, maxEntries, dirBrowseOpts{
		IncludeHidden:    a.IncludeHidden,
		RespectGitignore: respect,
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"path":    relPathOrDot(env.ProjRoot, abs),
		"tree":    text,
		"entries": count,
	}
	if truncated {
		out["truncated"] = true
	}
	return out, nil
}

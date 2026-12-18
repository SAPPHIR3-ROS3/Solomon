package tools

import (
	"encoding/json"
	"fmt"
	"os"
)

func signatureListDir(path, intent string) {}

type listDirArgs struct {
	Path             string `json:"path"`
	IncludeHidden    bool   `json:"includeHidden"`
	RespectGitignore *bool  `json:"respectGitignore"`
}

var listDirDump = toolDump{"listDir", "List one directory level (dirs first, then files). Optional includeHidden and respectGitignore.", signatureListDir}

func execListDir(env *Env, raw json.RawMessage) (any, error) {
	var a listDirArgs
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
		return nil, fmt.Errorf("listDir: not a directory: %s", a.Path)
	}
	respect := true
	if a.RespectGitignore != nil {
		respect = *a.RespectGitignore
	}
	entries, err := listDirectoryEntries(env.ProjRoot, abs, dirBrowseOpts{
		IncludeHidden:    a.IncludeHidden,
		RespectGitignore: respect,
	})
	if err != nil {
		return nil, err
	}
	list := make([]map[string]any, len(entries))
	for i, e := range entries {
		row := map[string]any{"name": e.Name, "type": e.Type}
		if e.Size > 0 {
			row["size"] = e.Size
		}
		list[i] = row
	}
	return map[string]any{
		"path":    relPathOrDot(env.ProjRoot, abs),
		"entries": list,
		"count":   len(list),
	}, nil
}

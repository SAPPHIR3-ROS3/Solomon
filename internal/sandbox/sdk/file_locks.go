package sdk

import "encoding/json"

type FileLock struct {
	Path    string `json:"path"`
	Agent   string `json:"agent"`
	Intent  string `json:"intent"`
	Mine    bool   `json:"mine"`
	Locked  bool   `json:"locked"`
	Since   string `json:"since"`
	Expires string `json:"expires"`
}

func LockFiles(paths []string, waitSeconds int, intent string) error {
	_, err := callTool("fileLock", map[string]any{"action": "lock", "paths": paths, "waitSeconds": waitSeconds, "intent": intent})
	return err
}

func UnlockFiles(paths []string, intent string) error {
	_, err := callTool("fileLock", map[string]any{"action": "unlock", "paths": paths, "intent": intent})
	return err
}

func ListFileLocks(intent string) ([]FileLock, error) {
	raw, err := callTool("fileLock", map[string]any{"action": "list", "intent": intent})
	if err != nil {
		return nil, err
	}
	var result struct {
		Locks []FileLock `json:"locks"`
	}
	err = json.Unmarshal(raw, &result)
	return result.Locks, err
}

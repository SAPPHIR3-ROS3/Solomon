package config

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/gofrs/flock"
)

// fileClaim lets one load move the secrets of config.toml to the backend.
// It is refused when another process holds the config lock, and the next load
// retries, or when config.toml is no longer what this load read (stale).
type fileClaim struct {
	path  string
	read  []byte
	held  bool
	lock  *flock.Flock
	stale bool
}

func (c *fileClaim) take() bool {
	if c.held {
		return true
	}
	lock := flock.New(filepath.Join(filepath.Dir(c.path), "config.lock"))
	if locked, err := lock.TryLock(); err != nil || !locked {
		return false
	}
	c.lock = lock
	current, err := os.ReadFile(c.path)
	c.stale = err != nil || !bytes.Equal(current, c.read)
	return !c.stale
}

func (c *fileClaim) release() {
	if c.lock != nil {
		_ = c.lock.Unlock()
		c.lock = nil
	}
}

// removePlaintextSecrets rewrites config.toml without secrets after
// hydrateSecrets moved them, and scrubs older backups. The caller holds the
// config lock.
func removePlaintextSecrets(r *Root, cfgPath string) {
	if err := saveUnlocked(r); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "removing secrets from config.toml failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return
	}
	scrubConfigBackups(filepath.Dir(cfgPath))
}

var backupSecretLine = regexp.MustCompile(`(?m)^[ \t]*(api_key|oauth_access_token|oauth_refresh_token|oauth_account_id|web_search_api_key)[ \t]*=.*(\r?\n|$)`)

// scrubConfigBackups removes secret lines from config backups written before
// the secrets moved to the vault.
func scrubConfigBackups(configDir string) {
	home, err := paths.SolomonHome()
	if err != nil {
		return
	}
	for _, dir := range []string{filepath.Join(home, "backup"), configDir} {
		matches, _ := filepath.Glob(filepath.Join(dir, "config.toml.*.bak"))
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil || !backupSecretLine.Match(data) {
				continue
			}
			if err := os.WriteFile(path, backupSecretLine.ReplaceAll(data, nil), 0o600); err != nil {
				logging.Log(logging.WARNING_LOG_LEVEL, "removing secrets from a config backup failed", logging.LogOptions{Params: map[string]any{"path": path, "err": err.Error()}})
			}
		}
	}
}

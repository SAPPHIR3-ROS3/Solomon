package config

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/gofrs/flock"
	to "github.com/pelletier/go-toml/v2"
)

func normalizeRoot(r *Root) {
	if r == nil {
		return
	}

	for name, p := range r.Providers {
		if p == nil {
			delete(r.Providers, name)
			continue
		}

		if strings.TrimSpace(p.Name) == "" {
			p.Name = name
		}
	}

	r.Tools.CursorInternalTools = false
	migrateMisnamedCursorSub(r)
}

func validateRoot(ctx context.Context, r *Root) error {
	if r == nil {
		return nil
	}
	if err := ValidateServerPort(r.ServerPort); err != nil {
		return err
	}
	// Loading and saving preferences must not depend on provider network calls.
	return validateRoles(ctx, r, false)
}

func Load() (*Root, error) { return load(true, false) }

func loadLocked() (*Root, error) { return load(true, true) }

// loadWithoutSecrets reads config.toml without asking the secret backend. The
// backend itself needs settings (the daemon port) to reach the daemon.
func loadWithoutSecrets() (*Root, error) { return load(false, false) }

func load(secrets, locked bool) (*Root, error) {
	cfgPath, err := paths.ConfigPath()
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config path resolve failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return nil, err
	}
	if err := paths.KeepPrivate(cfgPath); err != nil {
		logging.Log(logging.WARNING_LOG_LEVEL, "config file is open to other users", logging.LogOptions{Params: map[string]any{"path": cfgPath, "err": err.Error()}})
	}
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logging.Log(logging.ERROR_LOG_LEVEL, "config read failed", logging.LogOptions{Params: map[string]any{"path": cfgPath, "err": err.Error()}})
		}
		return nil, err
	}
	r, err := decodeRoot(b)
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config unmarshal failed", logging.LogOptions{Params: map[string]any{"path": cfgPath, "err": err.Error()}})
		return nil, err
	}
	normalizeRoot(r)
	r.secretsInFile = snapshotSecrets(r)
	if secrets {
		claim := &fileClaim{path: cfgPath, read: b, held: locked}
		if hydrateSecrets(r, claim.take) {
			removePlaintextSecrets(r, cfgPath)
		}
		claim.release()
		if claim.stale {
			return load(secrets, locked)
		}
	}
	if err := LoadModelVisibility(r); err != nil {
		return nil, err
	}
	if err := validateRoot(context.Background(), r); err != nil {
		return nil, err
	}
	return r, nil
}

func decodeRoot(b []byte) (*Root, error) {
	var leg rootLegacyFile
	if bytes.Contains(b, []byte("[[providers]]")) {
		if err := to.Unmarshal(b, &leg); err != nil {
			return nil, err
		}
		return rootFromLegacy(&leg), nil
	}
	var f rootFile
	if err := to.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	r := rootFromFile(&f)
	if len(r.Providers) == 0 && to.Unmarshal(b, &leg) == nil && len(leg.Providers) > 0 {
		return rootFromLegacy(&leg), nil
	}
	if len(r.RecentModels) == 0 && bytes.Contains(b, []byte("[[recent_model_uses]]")) && to.Unmarshal(b, &leg) == nil {
		for i := len(leg.RecentModelUses) - 1; i >= 0; i-- {
			NoteRecentModelUse(r, leg.RecentModelUses[i].Provider, leg.RecentModelUses[i].Model)
		}
	}
	return r, nil
}

func Save(r *Root) error {
	path, err := paths.ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(filepath.Dir(path), "config.lock"))
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Unlock()
	return saveUnlocked(r)
}

func saveUnlocked(r *Root) error {
	if r != nil && (r.programmingLanguagesSnapshot == programmingLanguagesFingerprint(r.ProgrammingLanguages) || r.ProgrammingLanguages == nil) {
		latest, err := ReadProgrammingLanguages()
		if err != nil {
			return err
		}
		r.ProgrammingLanguages = latest
	}
	// Preserve GUI preferences from newer targeted writes when saving a stale
	// runtime snapshot. Explicit changes to GUI on the Root are still respected.
	if r != nil && (r.guiSnapshot == guiFingerprint(r.GUI) || (r.guiSnapshot == "" && guiFingerprint(r.GUI) == guiFingerprint(GUISettings{}))) {
		latest, err := ReadGUISettings()
		if err == nil {
			r.GUI = latest
		} else if !os.IsNotExist(err) {
			return err
		}
	}

	if r != nil && r.AgentPermissions == r.agentPermissionsSnapshot {
		latest, err := readAgentPermissionDefaults()
		if err != nil {
			return err
		}
		r.AgentPermissions = latest
	}

	normalizeRoot(r)
	if err := validateRoot(context.Background(), r); err != nil {
		return err
	}

	cfgPath, err := paths.ConfigPath()
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config path resolve failed on save", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return err
	}

	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config mkdir failed", logging.LogOptions{Params: map[string]any{"path": filepath.Dir(cfgPath), "err": err.Error()}})
		return err
	}

	allowed, err := storeSecrets(r)
	if err != nil {
		return err
	}
	if keepingVault() {
		rememberExpiries(r)
		return nil
	}
	file := rootToFile(r)
	previous, known := storedModelDefaults(cfgPath)
	if known {
		keepStoredModelDefaults(r, file, previous)
	}
	limitFileSecrets(file, allowed)
	buf, err := to.Marshal(file)
	if err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config marshal failed", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		return err
	}

	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o600); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config write temp failed", logging.LogOptions{Params: map[string]any{"path": tmp, "err": err.Error()}})
		return err
	}

	if err := os.Rename(tmp, cfgPath); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "config rename failed", logging.LogOptions{Params: map[string]any{"path": cfgPath, "err": err.Error()}})
		return err
	}

	if known && r != nil {
		logCurrentChange(previous.Current, file.Current)
	}

	if r != nil && !vaultRequired() {
		r.secretSnapshot, r.secretsInFile = nil, snapshotSecrets(r)
	}
	r.currentSnapshot = r.Current
	r.agentPermissionsSnapshot = r.AgentPermissions
	r.guiSnapshot = guiFingerprint(r.GUI)
	r.programmingLanguagesSnapshot = programmingLanguagesFingerprint(r.ProgrammingLanguages)
	return nil
}

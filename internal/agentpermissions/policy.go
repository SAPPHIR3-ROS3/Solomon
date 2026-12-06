package agentpermissions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
)

type State struct {
	Revision uint64 `json:"revision"`
	Previous string `json:"previous,omitempty"`
	Files    string `json:"files"`
	MaxFiles string `json:"maxFiles"`
	Web      string `json:"web,omitempty"`
	MaxWeb   string `json:"maxWeb,omitempty"`
}

func fallback() State {
	policy := config.CompiledAgentPermissionPolicy()
	return State{Files: policy.Files, MaxFiles: policy.MaxFiles}
}

func (state State) Policy() config.AgentPermissionPolicy {
	policy := config.CompiledAgentPermissionPolicy()
	policy.Files, policy.MaxFiles = state.Files, state.MaxFiles
	if state.Web != "" {
		policy.Web = state.Web
	}
	if state.MaxWeb != "" {
		policy.MaxWeb = state.MaxWeb
	}
	return policy
}

func (state State) Digest() string {
	bytes, _ := json.Marshal(state)
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}

func Read() (State, error) {
	data, err := readProtected()
	if errors.Is(err, os.ErrNotExist) {
		return fallback(), nil
	}
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	if _, err := state.Policy().ResolveFileAccess(""); err != nil || state.Revision == 0 || !validDigest(state.Previous) {
		return State{}, fmt.Errorf("invalid protected Agent Permissions state")
	}
	if _, err := state.Policy().ResolveWebAccess(""); err != nil {
		return State{}, err
	}
	return state, nil
}

func validDigest(value string) bool {
	bytes, err := hex.DecodeString(value)
	return err == nil && len(bytes) == sha256.Size
}

func Active() config.AgentPermissionPolicy {
	state, err := Read()
	if err != nil {
		return fallback().Policy()
	}
	return state.Policy()
}

func (state State) WithFileAccess(level string, changeDefault bool) (State, error) {
	if !config.ValidFileAccess(level) {
		return State{}, fmt.Errorf("unknown file access level %q", level)
	}
	next := state
	if changeDefault {
		next.Files = level
	} else {
		next.MaxFiles = level
		if _, err := next.Policy().ResolveFileAccess(""); err != nil {
			next.Files = level
		}
	}
	if _, err := next.Policy().ResolveFileAccess(""); err != nil {
		return State{}, err
	}
	if next.Files == state.Files && next.MaxFiles == state.MaxFiles {
		return state, nil
	}
	if state.Revision == ^uint64(0) {
		return State{}, fmt.Errorf("Agent Permissions revision exhausted")
	}
	next.Revision++
	next.Previous = state.Digest()
	return next, nil
}

func CommitFileAccess(expected, level string, changeDefault bool) error {
	return CommitPermission(expected, "files", level, changeDefault)
}

func CommitPermission(expected, category, level string, changeDefault bool) error {
	if !IsAdministrator() {
		return fmt.Errorf("an elevated administrator session is required")
	}
	return updateProtected(func() ([]byte, error) {
		current, err := Read()
		if err != nil {
			return nil, err
		}
		if current.Digest() != expected {
			return nil, fmt.Errorf("Agent Permissions changed; review and confirm the new values")
		}
		next, err := current.WithPermission(category, level, changeDefault)
		if err != nil || next == current {
			return nil, err
		}
		return json.Marshal(next)
	})
}

func (state State) WithPermission(category, level string, changeDefault bool) (State, error) {
	if category == "files" {
		return state.WithFileAccess(level, changeDefault)
	}
	if category != "web" || !config.ValidWebAccess(level) {
		return State{}, fmt.Errorf("invalid %s permission level %q", category, level)
	}
	current := state.Policy()
	next := state
	next.Web, next.MaxWeb = current.Web, current.MaxWeb
	if changeDefault {
		next.Web = level
	} else {
		next.MaxWeb = level
		if _, err := next.Policy().ResolveWebAccess(""); err != nil {
			next.Web = level
		}
	}
	if _, err := next.Policy().ResolveWebAccess(""); err != nil {
		return State{}, err
	}
	if next.Web == current.Web && next.MaxWeb == current.MaxWeb {
		return state, nil
	}
	if state.Revision == ^uint64(0) {
		return State{}, fmt.Errorf("Agent Permissions revision exhausted")
	}
	next.Revision++
	next.Previous = state.Digest()
	return next, nil
}

func (state State) ChangeSummary(category string, next State) string {
	before, after := state.Policy(), next.Policy()
	if category == "web" {
		return fmt.Sprintf("Web default: %s → %s\nWeb maximum: %s → %s", before.Web, after.Web, before.MaxWeb, after.MaxWeb)
	}
	return fmt.Sprintf("Files default: %s → %s\nFiles maximum: %s → %s", before.Files, after.Files, before.MaxFiles, after.MaxFiles)
}

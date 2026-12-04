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
}

func fallback() State {
	policy := config.CompiledAgentPermissionPolicy()
	return State{Files: policy.Files, MaxFiles: policy.MaxFiles}
}

func (state State) Policy() config.AgentPermissionPolicy {
	policy := config.CompiledAgentPermissionPolicy()
	policy.Files, policy.MaxFiles = state.Files, state.MaxFiles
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
		next, err := current.WithFileAccess(level, changeDefault)
		if err != nil || next == current {
			return nil, err
		}
		return json.Marshal(next)
	})
}

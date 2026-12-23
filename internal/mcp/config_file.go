package mcp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
)

// Only the daemon rewrites configuration files (vault references, the GUI
// switch), so a lock inside the process is enough.
var editMu sync.Mutex

// EditConfigFile rewrites the MCP configuration file in use with what edit
// returns for its current content; nil leaves it unchanged.
func EditConfigFile(edit func([]byte) ([]byte, error)) error {
	path, err := paths.MCPConfigPath()
	if err != nil {
		return err
	}
	return editFile(path, edit)
}

func editFile(path string, edit func([]byte) ([]byte, error)) error {
	editMu.Lock()
	defer editMu.Unlock()
	// Write the real file, so a link to it stays a link.
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	edited, err := edit(current)
	if err != nil || edited == nil {
		return err
	}
	// Do not undo what an editor just saved.
	if latest, err := os.ReadFile(path); err != nil || !bytes.Equal(latest, current) {
		return errors.Join(errors.New(filepath.Base(path)+" changed while it was being updated"), err)
	}
	return replaceFile(path, edited)
}

func replaceFile(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".mcp-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(data)
	if err = errors.Join(err, temporary.Chmod(0o600), temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

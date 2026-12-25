package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/tui/state"
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) resumePath() string {
	if m.configPath == "" {
		return ""
	}
	workspace := os.Getenv("SOLOMON_TUI_WORKSPACE")
	if workspace == "" {
		workspace = "."
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	return filepath.Join(filepath.Dir(m.configPath), "sessions", fmt.Sprintf("%x.json", sha256.Sum256([]byte(root))))
}

func (m model) rememberChat() model {
	if path := m.resumePath(); path != "" && m.backend.chat != "" && !m.foreignChat() {
		if err := state.Save(path, "last-chat", m.backend.chat); err != nil {
			m.liveError = cleanNotice(err)
		}
	}
	return m
}

func (m model) restoreLastChat() (model, tea.Cmd) {
	var id string
	if path := m.resumePath(); path != "" {
		if _, err := state.Load(path, &id); err != nil && !os.IsNotExist(err) {
			m.liveError = cleanNotice(err)
		}
	}
	if id == "" {
		return m, nil
	}
	next, cmd := m.requestSessions(id)
	return next.(model), cmd
}

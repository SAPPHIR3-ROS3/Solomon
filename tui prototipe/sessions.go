package main

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"slices"
	"solomon-tui-prototypes/daemon"
	"strings"
	"time"
)

type sessionsMsg struct {
	generation            uint64
	client                *daemon.Client
	project, chat, status string
	notice                string
	messages              []message
	err                   error
}

func (m model) requestSessions(id string, pinCommand ...string) (tea.Model, tea.Cmd) {
	if m.backend.active || m.sessionLoading {
		return m, nil
	}
	m.sessionLoading = true
	m.status = "Loading sessions…"
	m.draft = nil
	generation := m.backend.generation
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result := sessionsMsg{generation: generation, chat: id}
		c, err := daemon.Discover(ctx, "")
		if err != nil {
			result.err = err
			return result
		}
		p, err := c.CurrentProject(ctx, os.Getenv("SOLOMON_TUI_WORKSPACE"))
		result.client, result.project, result.err = c, p.ID, err
		if err != nil {
			return result
		}
		if len(pinCommand) > 0 {
			target := ""
			if len(pinCommand) == 3 {
				target = pinCommand[2]
			}
			result.err = c.ChangeChatPin(ctx, p.ID, strings.TrimPrefix(pinCommand[0], "/"), pinCommand[1], target)
			result.notice = "Pinned chats updated. Use /sessions to see the order."
			return result
		}
		if id == "" {
			lines := []string{"Saved sessions", "Use /resume <chat ID> to open a session.", "Use /pin <ID>, /unpin <ID>, or /swap <ID> <ID>."}
			for _, chat := range p.Chats {
				label := chat.Title
				if slices.Contains(p.PinnedChats, chat.ID) {
					label = "[Pinned] " + label
				}
				lines = append(lines, fmt.Sprintf("%s  %s", chat.ID, label))
			}
			if len(p.Chats) == 0 {
				lines = append(lines, "No saved sessions.")
			}
			result.messages = []message{{"NOTICE", strings.Join(lines, "\n")}}
			return result
		}
		return result.load(ctx)
	}
}

func (result sessionsMsg) load(ctx context.Context) sessionsMsg {
	chat, err := result.client.LoadChat(ctx, result.project, result.chat)
	if err != nil {
		result.err = err
		return result
	}
	result.status = chat.Status
	for _, entry := range chat.Messages {
		role := ""
		switch entry.Role {
		case "user":
			role = "YOU"
		case "assistant":
			role = "SOLOMON"
		}
		if role != "" && entry.Content != "" {
			result.messages = append(result.messages, message{role, entry.Content})
		}
	}
	return result
}

func (m model) applySessions(result sessionsMsg) model {
	if m.backend.generation != result.generation {
		return m
	}
	m.sessionLoading = false
	if result.err != nil {
		m.status = cleanNotice(result.err)
		m.sidebar.Notice = m.status
		return m
	}
	if result.notice != "" {
		m.status = result.notice
		return m
	}
	if result.chat == "" {
		m.messages = append(m.messages, result.messages...)
		m.scroll = 0
		m.status = "Saved sessions"
		return m
	}
	m = m.newThread()
	m.backend.client, m.backend.project, m.backend.chat = result.client, result.project, result.chat
	m.messages = result.messages
	m = m.rememberChat()
	m.status = "Session opened"
	if result.status == "running" {
		m.status = "Session running; reopen to refresh"
	}
	return m
}

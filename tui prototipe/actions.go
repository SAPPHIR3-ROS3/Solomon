package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"solomon-tui-prototypes/daemon"
)

type messageActionResult struct {
	generation     uint64
	status, resend string
	snapshot       *daemon.Chat
	err            error
}

func (m model) requestMessageAction(fields []string) (tea.Model, tea.Cmd) {
	action := fields[0]
	c, project, chat := m.backend.client, m.backend.project, m.backend.chat
	if c == nil || chat == "" {
		m.status = "Open a saved chat first"
		return m, nil
	}
	if (action == "/messages" && len(fields) != 1) || ((action == "/copy" || action == "/resend") && len(fields) != 2) || (action == "/delete-message" && (len(fields) != 3 || fields[2] != "confirm")) {
		m.status = "Usage: /messages · /copy ID · /resend ID · /delete-message ID confirm"
		return m, nil
	}
	m.sessionLoading = true
	m.draft = nil
	generation := m.backend.generation
	return m, func() tea.Msg {
		result := messageActionResult{generation: generation}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		saved, err := c.LoadChat(ctx, project, chat)
		if err != nil {
			result.err = err
			return result
		}
		if action == "/messages" {
			var lines []string
			for _, entry := range saved.Messages {
				if entry.ID == "" || (entry.Role != "assistant" && entry.Role != "user") {
					continue
				}
				preview := []rune(strings.Join(strings.Fields(entry.Content), " "))
				if len(preview) > 56 {
					preview = append(preview[:56], '…')
				}
				lines = append(lines, fmt.Sprintf("%s · %s · %s", entry.ID, entry.Role, string(preview)))
			}
			result.status = strings.Join(lines, "\n")
			if result.status == "" {
				result.status = "No saved messages"
			}
			return result
		}
		for _, entry := range saved.Messages {
			if entry.ID != fields[1] || (entry.Role != "user" && entry.Role != "assistant") {
				continue
			}
			switch action {
			case "/copy":
				_, result.err = fmt.Fprintf(os.Stderr, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(entry.Content)))
				result.status = "Message copied"
			case "/resend":
				if saved.Status == "running" || entry.Role != "user" || strings.TrimSpace(entry.Content) == "" {
					result.err = fmt.Errorf("only a non-empty user message in an idle chat can be resent")
					return result
				}
				result.resend = entry.Content
			case "/delete-message":
				if result.err = c.DeleteMessage(ctx, project, chat, entry.ID); result.err != nil {
					return result
				}
				updated, err := c.LoadChat(ctx, project, chat)
				if err != nil {
					result.err = fmt.Errorf("message deleted; reload failed: %w", err)
					return result
				}
				result.snapshot = &updated
				result.status = "Message deleted"
			}
			return result
		}
		result.err = fmt.Errorf("message not found")
		return result
	}
}

func (m model) applyMessageAction(v messageActionResult) (tea.Model, tea.Cmd) {
	if v.generation != m.backend.generation {
		return m, nil
	}
	m.sessionLoading = false
	if v.err != nil {
		m.status = cleanNotice(v.err)
		return m, nil
	}
	if v.resend != "" {
		return m.sendBackend(v.resend)
	}
	if v.snapshot != nil {
		var entries []message
		for _, item := range v.snapshot.Messages {
			switch item.Role {
			case "user":
				entries = append(entries, message{"YOU", item.Content})
			case "assistant":
				entries = append(entries, message{"SOLOMON", item.Content})
			}
		}
		m = m.loadMessages(entries)
	}
	if strings.Contains(v.status, "\n") || strings.Contains(v.status, " · ") {
		m.messages = append(m.messages, message{"NOTICE", "Saved messages\n" + v.status})
		m.scroll = 0
	}
	m.status = strings.SplitN(v.status, "\n", 2)[0]
	return m, nil
}

package main

import (
	tea "github.com/charmbracelet/bubbletea"
	"solomon-tui-prototypes/attachments"
	"strings"
)

func (m model) runSlashCommand(input string) (model, bool) {
	command := strings.TrimSpace(input)
	if !strings.HasPrefix(command, "/") {
		return m, false
	}
	if fields := strings.Fields(command); len(fields) > 0 && fields[0] == "/agent-permissions" {
		return m, false
	}
	switch command {
	case "/components":
		m.componentOpen = true
	case "/clear", "/new":
		m = m.newThread()
	case "/demo":
		m = m.loadMessages(sampleMessages())
	case "/artifacts":
		m = m.loadMessages(galleryMessages())
	case "/image":
		m = m.loadMessages(imageMessages())
	case "/agent":
		m.selected = 0
	case "/chat":
		m.selected = 1
	case "/help":
		m.messages = append(m.messages, message{"NOTICE", "Keyboard shortcuts\nF5 archive · F6 gallery · Ctrl+N new thread\nPgUp/PgDown and mouse wheel scroll · Alt+Up/Down jump artifacts\nCtrl+O toggle one card · Ctrl+D toggle all cards\nCtrl+P model · Ctrl+R reasoning · / shows commands\nCtrl+J or Alt+Enter adds a newline · Ctrl+Q exits"})
	default:
		m.messages = append(m.messages, message{"NOTICE", "Unknown command\n" + command + "\nType / to see the supported commands."})
	}
	m.history = append(m.history, command)
	m.historyIndex = -1
	m.draft = nil
	m.suggestion = 0
	m.menuHidden = false
	return m, true
}

func (m model) submitPrompt() (tea.Model, tea.Cmd) {

	if m.palette {
		m.palette = false
		return m, nil
	}
	prompt := strings.TrimSpace(string(m.draft))
	if images, handled, err := attachments.ReadPaths(prompt); handled {
		if err != nil {
			m.status = "Attachment failed: " + err.Error()
			return m, nil
		}
		m.draft = nil
		return m.attachImages(images), nil
	}
	if fields := strings.Fields(prompt); len(fields) > 0 && fields[0] == "/sidebar" {
		return m.sidebarCommand(fields[1:])
	}
	if m.sessionLoading || m.attachmentLoading {
		return m, nil
	}
	if prompt == "/sessions" || prompt == "/resume" || strings.HasPrefix(prompt, "/resume ") {
		id := ""
		if prompt != "/sessions" {
			id = strings.TrimSpace(strings.TrimPrefix(prompt, "/resume"))
		}
		return m.requestSessions(id)
	}
	if m.backend.active {
		if prompt == "/stop" {
			return m.stopBackend()
		}
		return m, nil
	}
	if fields := strings.Fields(prompt); len(fields) > 0 {
		switch fields[0] {
		case "/pin", "/unpin", "/swap":
			expected := 2
			if fields[0] == "/swap" {
				expected = 3
			}
			if len(fields) != expected {
				m.status = "Use /pin <ID>, /unpin <ID>, or /swap <ID> <ID>."
				return m, nil
			}
			return m.requestSessions("", fields...)
		case "/messages", "/copy", "/resend", "/delete-message":
			return m.requestMessageAction(fields)
		}
	}
	if updated, handled := m.runSlashCommand(prompt); handled {
		return updated, nil
	}
	if prompt != "" && len(m.streaming) == 0 {
		return m.sendBackend(prompt)
	}

	return m, nil
}

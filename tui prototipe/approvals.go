package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"solomon-tui-prototypes/daemon"
)

type webApprovalState struct {
	request                 *daemon.WebApproval
	project, chat           string
	action, section, offset int
	saving                  bool
	err                     string
}

type webApprovalPoll struct {
	project, chat string
	requests      []daemon.WebApproval
	err           error
	secrets       []daemon.SecretRequest
	secretErr     error
}

type webApprovalDecision struct {
	project, chat, id string
	err               error
}

type webApprovalAction struct {
	id, label string
}

func (m model) pollWebApproval() tea.Cmd {
	client, project, chat := m.backend.client, m.backend.project, m.backend.chat
	return tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg {
		result := webApprovalPoll{project: project, chat: chat}
		if client != nil && project != "" && chat != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			result.requests, result.err = client.WebApprovals(ctx, project, chat)
			result.secrets, result.secretErr = client.SecretRequests(ctx, project, chat)
		}
		return result
	})
}

func (m model) updateWebApprovals(poll webApprovalPoll) (tea.Model, tea.Cmd) {
	m = m.updateSecret(poll)
	if m.webApproval.project != m.backend.project || m.webApproval.chat != m.backend.chat {
		m.webApproval = webApprovalState{project: m.backend.project, chat: m.backend.chat}
	}
	if poll.project != m.backend.project || poll.chat != m.backend.chat || poll.err != nil || m.webApproval.saving {
		return m, m.pollWebApproval()
	}
	if len(poll.requests) == 0 {
		m.webApproval.request = nil
	} else if m.webApproval.request == nil || m.webApproval.request.ID != poll.requests[0].ID {
		request := poll.requests[0]
		m.webApproval = webApprovalState{request: &request, project: poll.project, chat: poll.chat, action: -1}
	}
	return m, m.pollWebApproval()
}

func approvalActions(request *daemon.WebApproval) []webApprovalAction {
	actions := []webApprovalAction{{"once", "Allow once"}}
	if request.Mode == "ask-new-links" && request.Reusable {
		actions = []webApprovalAction{{"link", "Allow link"}}
		if len(request.Sections) > 0 {
			actions = append(actions, webApprovalAction{"section", "Allow section"}, webApprovalAction{"chat-section", "Allow section for this chat"})
		}
	}
	return append(actions, webApprovalAction{"deny", "Deny"})
}

func (m model) webApprovalKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	pending := &m.webApproval
	if pending.saving || pending.project != m.backend.project || pending.chat != m.backend.chat {
		return m, nil
	}
	actions := approvalActions(pending.request)
	switch key.String() {
	case "up":
		pending.action = max(0, pending.action-1)
	case "down", "tab":
		pending.action = (pending.action + 1) % len(actions)
	case "left", "right":
		count := len(pending.request.Sections)
		if count > 0 {
			step := 1
			if key.String() == "left" {
				step = -1
			}
			pending.section = (pending.section + count + step) % count
			pending.offset = 0
		}
	case "pgup":
		pending.offset = max(0, pending.offset-5)
	case "pgdown":
		pending.offset = min(pending.offset+5, len(pending.lines(min(86, m.width-4)-4))-1)
	case "enter", "esc":
		if key.String() == "esc" {
			pending.action = len(actions) - 1
		}
		if pending.action < 0 {
			return m, nil
		}
		action := actions[pending.action].id
		section := ""
		if action == "section" || action == "chat-section" {
			section = pending.request.Sections[pending.section]
		}
		pending.saving = true
		pending.err = ""
		id, project, chat, client := pending.request.ID, pending.project, pending.chat, m.backend.client
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			return webApprovalDecision{project: project, chat: chat, id: id, err: client.DecideWebApproval(ctx, project, chat, id, action, section)}
		}
	}
	return m, nil
}

func (m model) finishWebApproval(result webApprovalDecision) (tea.Model, tea.Cmd) {
	pending := &m.webApproval
	if pending.request == nil || pending.request.ID != result.id || pending.project != result.project || pending.chat != result.chat {
		return m, nil
	}
	pending.saving = false
	if result.err != nil {
		pending.err = approvalText(result.err.Error())
	} else {
		pending.request = nil
	}
	return m, nil
}

func (m model) webApprovalDialog() string {
	pending := m.webApproval
	request := pending.request
	width := min(86, m.width-4)
	actions := approvalActions(request)
	rows := []string{bold("Web access", gold)}
	if request.Kind == "usage" {
		rows[0] = bold("Usage approval", gold)
	}
	if request.Query != "" {
		rows[0] = bold("Web search", gold)
	}
	if count := len(request.Redirects); count > 0 {
		rows = append(rows, fmt.Sprintf("Redirects · %d", count))
	}
	lines := pending.lines(width - 4)
	available := min(8, max(1, m.height-len(rows)-len(actions)-8))
	offset := min(pending.offset, max(0, len(lines)-available))
	end := min(len(lines), offset+available)
	rows = append(rows, lines[offset:end]...)
	if len(lines) > available {
		rows = append(rows, fmt.Sprintf("PgUp/PgDn · lines %d–%d of %d", offset+1, end, len(lines)))
	}
	for i, action := range actions {
		if pending.action == i {
			rows = append(rows, bold("› "+action.label, gold))
		} else {
			rows = append(rows, "  "+action.label)
		}
	}
	hint := "↑/↓ Choose · Enter Confirm · Esc Deny"
	if len(request.Sections) > 1 {
		rows = append(rows, "←/→ Change section")
	}
	if pending.saving {
		hint = "Sending decision…"
	}
	if pending.err != "" {
		rows = append(rows, pending.err)
	}
	rows = append(rows, text(hint, muted))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box(strings.Join(rows, "\n"), width, len(rows)+2, border))
}

func (pending webApprovalState) lines(width int) []string {
	request := pending.request
	destination := request.URL
	if request.Query != "" {
		destination = request.Query
	}
	details := []string{strings.TrimSpace(approvalText(request.Method) + " " + approvalText(destination))}
	if request.Kind == "usage" {
		target := "Sandbox"
		if request.Host {
			target = "Host execution"
		}
		details = []string{fmt.Sprintf("%s · %s · %s", approvalText(request.ParentTool), approvalText(request.Tool), target)}
		if request.Command == "" {
			details = append(details, approvalText(string(request.Arguments)))
		} else {
			if request.Intent != "" {
				details = append(details, approvalText(request.Intent))
			}
			if destination != "" {
				details = append(details, approvalText(strings.TrimSpace(destination+" "+request.Address)))
			}
			for line := range strings.SplitSeq(request.Command, "\n") {
				details = append(details, approvalText(strings.ReplaceAll(line, "\t", "    ")))
			}
		}
	}
	if len(request.Sections) > 0 {
		details = append(details, fmt.Sprintf("Section %d/%d · %s", pending.section+1, len(request.Sections), approvalText(request.Sections[pending.section])))
	}
	for _, hop := range request.Redirects {
		label := fmt.Sprint(hop.Status)
		if hop.Status == 0 {
			label = "Page refresh"
			if hop.Kind == "scriptInitiated" {
				label = "JavaScript"
			}
		}
		details = append(details, fmt.Sprintf("%s · %s → %s", label, approvalText(hop.From), approvalText(hop.To)))
	}
	return strings.Split(ansi.Hardwrap(strings.Join(details, "\n"), max(1, width), true), "\n")
}

func approvalText(input string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, input)
}

func (m model) withUsageApprovalFixture() model {
	m.webApproval = webApprovalState{request: &daemon.WebApproval{ID: "usage-fixture", Mode: "usage", Kind: "usage", Tool: "shell", ParentTool: "orchestrate", ToolCallID: "parent", Host: true, Intent: "verify host approval", Command: "printf approved-command\nprintf second-line", Arguments: json.RawMessage(`{"command":"printf approved-command","intent":"verify host approval","trueshell":true}`)}, action: -1}
	return m
}

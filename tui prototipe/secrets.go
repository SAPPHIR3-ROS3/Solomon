package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"solomon-tui-prototypes/daemon"
	"solomon-tui-prototypes/hidden"
)

var secretActions = []string{"Type the secret", "Decline"}

type secretState struct {
	request           *daemon.SecretRequest
	project, chat     string
	answered          string
	action            int
	typing, answering bool
	cancel            context.CancelFunc
	err               string
}

type secretResult struct {
	id    string
	typed bool
	err   error
}

func (m model) secretShown() bool {
	return m.secret.request != nil && (m.secret.typing || m.webApproval.request == nil)
}

func (m model) updateSecret(poll webApprovalPoll) model {
	state := &m.secret
	if state.project != m.backend.project || state.chat != m.backend.chat {
		m = m.closeSecret()
		m.secret = secretState{project: m.backend.project, chat: m.backend.chat}
	}
	if poll.project != m.backend.project || poll.chat != m.backend.chat || poll.secretErr != nil || state.answering && !state.typing {
		return m
	}
	var next *daemon.SecretRequest
	for _, request := range poll.secrets {
		if request.ID != state.answered {
			next = &request
			break
		}
	}
	if next != nil && state.request != nil && next.ID == state.request.ID {
		return m
	}
	m = m.closeSecret()
	if next != nil {
		m.secret.request, m.secret.action = next, -1
	}
	return m
}

func (m model) closeSecret() model {
	if m.secret.cancel != nil {
		m.secret.cancel()
	}
	m.secret = secretState{project: m.secret.project, chat: m.secret.chat, answered: m.secret.answered}
	return m
}

func (m model) secretKey(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	state := &m.secret
	if state.answering {
		return m, nil
	}
	switch key.String() {
	case "up":
		state.action = max(0, state.action-1)
	case "down", "tab":
		state.action = (state.action + 1) % len(secretActions)
	case "esc":
		return m.answerSecret(false)
	case "enter":
		if state.action >= 0 {
			return m.answerSecret(state.action == 0)
		}
	}
	return m, nil
}

func (m model) answerSecret(typed bool) (tea.Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	state := &m.secret
	state.answering, state.typing, state.cancel, state.err = true, typed, cancel, ""
	input, client, project, chat, id := m.secretInput, m.backend.client, state.project, state.chat, state.request.ID
	answer := func() tea.Msg {
		defer cancel()
		result := secretResult{id: id, typed: typed}
		var value []byte
		if typed {
			value, result.err = input.Read(ctx, os.Stdin)
			defer clear(value)
		}
		declined := !typed || errors.Is(result.err, hidden.ErrDeclined)
		if result.err != nil && !declined {
			return result
		}
		sending, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		if declined {
			result.err = client.DeclineSecret(sending, project, chat, id)
		} else {
			result.err = client.SendSecret(sending, project, chat, id, value)
		}
		return result
	}
	if typed {
		return m, tea.Sequence(tea.DisableMouse, answer)
	}
	return m, answer
}

func (m model) finishSecret(result secretResult) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	if result.typed && m.liveCfg.Mouse {
		command = tea.EnableMouseCellMotion
	}
	state := &m.secret
	if state.request == nil || state.request.ID != result.id {
		return m, command
	}
	if result.err != nil {
		state.answering, state.typing, state.cancel, state.action = false, false, nil, -1
		state.err = approvalText(result.err.Error())
		return m, command
	}
	state.answered = result.id
	return m.closeSecret(), command
}

func (m model) secretDialog() string {
	state := m.secret
	width := min(86, m.width-4)
	rows := []string{bold("Secret request", gold)}
	details := approvalText(state.request.Reason) + "\n" + approvalText(state.request.Label)
	lines := strings.Split(ansi.Hardwrap(details, max(1, width-4), true), "\n")
	rows = append(rows, lines[:min(len(lines), max(1, m.height-12))]...)
	hint := "↑/↓ Choose · Enter Confirm · Esc Decline"
	switch {
	case state.typing:
		rows = append(rows, "", bold("Type it now and press Enter", gold), "The keys stay hidden. Ctrl+C declines.")
		hint = "The model never sees it"
	case state.answering:
		hint = "Sending decision…"
	default:
		rows = append(rows, "")
		for i, action := range secretActions {
			if state.action == i {
				rows = append(rows, bold("› "+action, gold))
			} else {
				rows = append(rows, "  "+action)
			}
		}
	}
	if state.err != "" {
		rows = append(rows, ansi.Truncate(state.err, max(1, width-4), "…"))
	}
	rows = append(rows, text(hint, muted))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box(strings.Join(rows, "\n"), width, len(rows)+2, border))
}

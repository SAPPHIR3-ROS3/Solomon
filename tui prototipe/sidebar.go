package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/tui/state"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"solomon-tui-prototypes/daemon"
	"solomon-tui-prototypes/sidebar"
)

const (
	sidebarWidth    = 36
	sidebarMinWidth = 80
	sidebarRefresh  = 3 * time.Second
)

type sidebarMsg struct {
	request   uint64
	data      daemon.Sidebar
	activity  daemon.Activity
	workspace string
	err       error
}

type sidebarTick struct{ request uint64 }

type sidebarAction func(context.Context, *daemon.Client) error

func (m model) sidebarColumns() int {
	if !m.sidebar.Open || m.width < sidebarMinWidth {
		return 0
	}
	return sidebarWidth
}

func (m model) sidebarCovers() bool {
	return m.sidebar.Open && m.sidebar.Focused && m.sidebarColumns() == 0
}

func (m model) sidebarView(width, height int) string {
	return sidebar.View{
		State: m.sidebar, Current: m.backend.chat, Now: time.Now(), Width: width, Height: height,
		Colors: sidebar.Palette{Ink: ink, Muted: muted, Accent: gold, Live: cyan, Border: border},
	}.Render()
}

func (m model) withSidebar(page string) string {
	columns := m.sidebarColumns()
	if columns == 0 {
		return page
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, m.sidebarView(columns, m.height-1), fit(page, m.width-columns, m.height-1))
}

func (m model) loadSidebar(action sidebarAction) tea.Cmd {
	if !m.sidebar.Open {
		return nil
	}
	request, limit, workspace := m.sidebarRequest, m.sidebar.CompletedLimit(), m.sidebar.Workspace
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result := sidebarMsg{request: request, workspace: workspace}
		client, err := daemon.Discover(ctx, "")
		if err != nil {
			result.err = err
			return result
		}
		if action != nil {
			if result.err = action(ctx, client); result.err != nil {
				return result
			}
		}
		if result.workspace == "" {
			project, err := client.CurrentProject(ctx, os.Getenv("SOLOMON_TUI_WORKSPACE"))
			if err != nil {
				result.err = err
				return result
			}
			result.workspace = project.ID
		}
		if result.data, result.err = client.Sidebar(ctx, limit); result.err != nil {
			return result
		}
		result.activity, result.err = client.Activity(ctx)
		return result
	}
}

func (m model) refreshSidebar(action sidebarAction) (model, tea.Cmd) {
	m.sidebarRequest++
	return m, m.loadSidebar(action)
}

func (m model) applySidebar(result sidebarMsg) (tea.Model, tea.Cmd) {
	if result.request != m.sidebarRequest || !m.sidebar.Open {
		return m, nil
	}
	m.sidebar.Notice = cleanNotice(result.err)
	if result.workspace != "" {
		m.sidebar.Workspace = result.workspace
	}
	if result.err == nil {
		m.sidebar.Loaded, m.sidebar.Data, m.sidebar.Activity = true, result.data, result.activity
		if m.sidebar.Focused {
			m.sidebar = m.sidebar.Focus(m.backend.chat)
		}
	}
	return m, tea.Tick(sidebarRefresh, func(time.Time) tea.Msg { return sidebarTick{result.request} })
}

func (m model) sidebarPath() string {
	if m.configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(m.configPath), "sessions", "sidebar.json")
}

func (m model) restoreSidebar() model {
	if path := m.sidebarPath(); path != "" {
		if _, err := state.Load(path, &m.sidebar.Open); err != nil && !os.IsNotExist(err) {
			m.liveError = cleanNotice(err)
		}
	}
	return m
}

func (m model) showSidebar(open, focused bool, action sidebarAction) (model, tea.Cmd) {
	index, offset := m.scrollAnchor()
	atBottom := m.scroll == 0
	changed := m.sidebar.Open != open
	m.sidebar.Open, m.sidebar.Focused = open, false
	if open && (focused || m.sidebarColumns() == 0) {
		m.sidebar = m.sidebar.Focus(m.backend.chat)
	}
	if changed {
		if path := m.sidebarPath(); path != "" {
			if err := state.Save(path, "sidebar", open); err != nil {
				m.liveError = cleanNotice(err)
			}
		}
	}
	if !atBottom {
		m = m.restoreAnchor(index, offset)
	}
	if !changed && action == nil {
		return m, nil
	}
	return m.refreshSidebar(action)
}

func (m model) sidebarCommand(arguments []string) (tea.Model, tea.Cmd) {
	m.history = append(m.history, strings.TrimSpace("/sidebar "+strings.Join(arguments, " ")))
	m.historyIndex = -1
	m.draft = nil
	m.suggestion = 0
	m.menuHidden = false
	if len(arguments) == 0 {
		return m.showSidebar(!m.sidebar.Open, false, nil)
	}
	version := arguments[0]
	if len(arguments) != 1 || version != daemon.SidebarList && version != daemon.SidebarInbox {
		if !m.backend.active {
			m.messages = append(m.messages, message{"NOTICE", "Unknown sidebar version\nUse /sidebar v1 for the classic list or /sidebar v2 for the inbox."})
			m.scroll = 0
		}
		return m, nil
	}
	return m.showSidebar(true, false, func(ctx context.Context, client *daemon.Client) error {
		return client.SetSidebarVersion(ctx, version)
	})
}

func (m model) toggleSidebar() (tea.Model, tea.Cmd) {
	if m.sidebar.Open && !m.sidebar.Focused {
		m.sidebar = m.sidebar.Focus(m.backend.chat)
		return m, nil
	}
	return m.showSidebar(!m.sidebar.Open, true, nil)
}

func (m model) sidebarKey(key string) (tea.Model, tea.Cmd, bool) {
	page := max(1, m.height/4)
	switch action := m.liveCfg.Action("sidebar", key); {
	case action == "previous":
		m.sidebar = m.sidebar.Move(-1, m.height-1)
	case action == "next":
		m.sidebar = m.sidebar.Move(1, m.height-1)
	case action == "page_up", key == "f17":
		m.sidebar = m.sidebar.Move(-page, m.height-1)
	case action == "page_down", key == "f18":
		m.sidebar = m.sidebar.Move(page, m.height-1)
	case action == "open", action == "complete":
		if row, ok := m.sidebar.Selected(); ok {
			next, cmd := m.activateSidebar(row, action == "complete")
			return next, cmd, true
		}
	case action == "dismiss":
		m.sidebar.Focused = false
	case action == "", action == "cancel":
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m model) sidebarClick(value string) (tea.Model, tea.Cmd) {
	action, key, _ := strings.Cut(value, ":")
	row, ok := m.sidebar.Find(key)
	if !ok {
		return m, nil
	}
	m.sidebar.Cursor = key
	return m.activateSidebar(row, action == "complete")
}

func (m model) activateSidebar(row sidebar.Row, complete bool) (tea.Model, tea.Cmd) {
	if complete {
		if !row.CanComplete() {
			return m, nil
		}
		return m.refreshSidebar(func(ctx context.Context, client *daemon.Client) error {
			return client.CompleteChat(ctx, row.Project, row.Chat, !row.Done)
		})
	}
	if row.Kind == sidebar.Chat {
		return m.openSidebarChat(row)
	}
	m.sidebar = m.sidebar.Toggle(row)
	if row.Kind == sidebar.More {
		return m.refreshSidebar(nil)
	}
	return m, nil
}

func (m model) openSidebarChat(row sidebar.Row) (tea.Model, tea.Cmd) {
	if m.backend.active {
		m.sidebar.Notice = "Wait for the active run or use /stop first."
		return m, nil
	}
	if m.sessionLoading {
		return m, nil
	}
	m.sidebar.Focused = false
	m.sessionLoading = true
	generation := m.backend.generation
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result := sessionsMsg{generation: generation, project: row.Project, chat: row.Chat}
		if result.client, result.err = daemon.Discover(ctx, ""); result.err != nil {
			return result
		}
		return result.load(ctx)
	}
}

func (m model) foreignChat() bool {
	return m.sidebar.Workspace != "" && m.backend.project != m.sidebar.Workspace
}

package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
)

type apiActiveAgentProject struct {
	ID     string               `json:"id"`
	Name   string               `json:"name"`
	Agents []apiActiveAgentNode `json:"agents"`
}

type apiActiveAgentNode struct {
	SubagentDepth    int                  `json:"subagentDepth,omitempty"`
	ParentSubchatID  string               `json:"parentSubchatId,omitempty"`
	Model            string               `json:"model,omitempty"`
	Provider         string               `json:"provider,omitempty"`
	Reasoning        string               `json:"reasoning,omitempty"`
	Fast             *bool                `json:"fast,omitempty"`
	Intent           string               `json:"intent,omitempty"`
	Phase            string               `json:"phase,omitempty"`
	Kind             string               `json:"kind"`
	ID               string               `json:"id"`
	Title            string               `json:"title"`
	Status           string               `json:"status"`
	Task             string               `json:"task,omitempty"`
	ProjectID        string               `json:"projectID"`
	ParentChatID     string               `json:"parentChatID,omitempty"`
	ParentToolCallID string               `json:"parentToolCallID,omitempty"`
	RootChatID       string               `json:"rootChatID,omitempty"`
	Children         []apiActiveAgentNode `json:"children,omitempty"`
}

func (a *chatAPI) handleActiveAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	running := a.runningChatsByProject()
	projectSummaries, err := activeAgentProjectSummaries()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	projects := make([]apiActiveAgentProject, 0, len(projectSummaries))
	for _, project := range projectSummaries {
		agents := activeAgentsForProject(project, running[project.ID])
		if len(agents) == 0 {
			continue
		}
		projects = append(projects, apiActiveAgentProject{ID: project.ID, Name: project.Name, Agents: agents})
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects, "awaitingInput": a.chatsAwaitingInput()})
}

type apiAwaitingInput struct {
	ProjectID string `json:"projectID"`
	ChatID    string `json:"chatID"`
}

func (a *chatAPI) chatsAwaitingInput() []apiAwaitingInput {
	chats := []apiAwaitingInput{}
	keys := append(a.webAccess.PendingChats(), a.secretRequests.PendingChats()...)
	slices.Sort(keys)
	for _, key := range slices.Compact(keys) {
		if projectID, chatID, ok := strings.Cut(key, "\x00"); ok {
			chats = append(chats, apiAwaitingInput{ProjectID: projectID, ChatID: chatID})
		}
	}
	return chats
}

func activeAgentProjectSummaries() ([]apiProject, error) {
	mapPath, err := paths.ProjectsMapPath()
	if err != nil {
		return nil, err
	}
	projectMap, err := project.LoadMap(mapPath)
	if err != nil {
		return nil, err
	}
	projects := make([]apiProject, 0, len(projectMap))
	for root, id := range projectMap {
		if !safeProjectID(id) {
			continue
		}
		projects = append(projects, apiProject{ID: id, Name: activeAgentProjectName(root)})
	}
	return projects, nil
}

func activeAgentProjectName(root string) string {
	name := filepath.Base(filepath.Clean(root))
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(root) == filepath.Clean(home) {
		return "Home"
	}
	return name
}

func (a *chatAPI) activeRunCount() int {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	return len(a.active)
}

func (a *chatAPI) runningChatsByProject() map[string]map[string]struct{} {
	a.activeMu.Lock()
	defer a.activeMu.Unlock()
	out := make(map[string]map[string]struct{})
	for key := range a.active {
		projectID, chatID, ok := strings.Cut(key, "\x00")
		if !ok || projectID == "" || chatID == "" {
			continue
		}
		chats := out[projectID]
		if chats == nil {
			chats = make(map[string]struct{})
			out[projectID] = chats
		}
		chats[chatID] = struct{}{}
	}
	return out
}

func activeAgentsForProject(project apiProject, running map[string]struct{}) []apiActiveAgentNode {
	subs, err := chatstore.ListSubSessionHeaders(project.ID)
	if err != nil {
		subs = nil
	}
	liveSubs := make([]*chatstore.SubSession, 0, len(subs))
	subByID := make(map[string]*chatstore.SubSession)
	for _, sub := range subs {
		if sub == nil {
			continue
		}
		if sub.ProjectHex != "" && sub.ProjectHex != project.ID {
			continue
		}
		if liveSubagentStatus(sub.Status) {
			if full, err := chatstore.ReadSubSession(project.ID, sub.Origin, sub.ID); err == nil {
				sub = full
			}
			liveSubs = append(liveSubs, sub)
		}
		subByID[sub.ID] = sub
	}
	included := make(map[string]bool)
	for _, sub := range liveSubs {
		included[sub.ID] = true
	}
	for index := 0; index < len(liveSubs); index++ {
		_, parentID := subagentHierarchy(project.ID, liveSubs[index])
		if parentID == "" {
			parentID = liveSubs[index].ParentChatID
		}
		if parent := subByID[parentID]; parent != nil && !included[parentID] {
			included[parentID] = true
			if full, err := chatstore.ReadSubSession(project.ID, parent.Origin, parent.ID); err == nil {
				parent = full
			}
			liveSubs = append(liveSubs, parent)
		}
	}
	chatTitles := make(map[string]string, len(project.Chats))
	for _, chat := range project.Chats {
		chatTitles[chat.ID] = chat.Title
	}
	shownChats := make(map[string]struct{})
	for chatID := range running {
		shownChats[chatID] = struct{}{}
	}
	for _, sub := range liveSubs {
		rootID := rootChatID(sub.ParentChatID, chatTitles, subByID)
		if rootID != "" {
			shownChats[rootID] = struct{}{}
		}
	}
	project.Chats = activeAgentChatSummaries(project.ID, shownChats, project.Chats)
	chatTitles = make(map[string]string, len(project.Chats))
	for _, chat := range project.Chats {
		chatTitles[chat.ID] = chat.Title
	}
	children := make(map[string][]apiActiveAgentNode)
	orphans := make([]apiActiveAgentNode, 0)
	for _, sub := range liveSubs {
		node := subagentNode(project.ID, sub, chatTitles, subByID)
		parentID := strings.TrimSpace(node.ParentSubchatID)
		if parentID == "" {
			parentID = strings.TrimSpace(sub.ParentChatID)
		}
		if _, isSub := subByID[parentID]; isSub {
			children[parentID] = append(children[parentID], node)
			continue
		}
		if _, isChat := shownChats[parentID]; isChat && parentID != "" {
			children[parentID] = append(children[parentID], node)
			continue
		}
		orphans = append(orphans, node)
	}
	agents := make([]apiActiveAgentNode, 0, len(shownChats)+len(orphans))
	seen := make(map[string]struct{})
	for _, chat := range project.Chats {
		if _, ok := shownChats[chat.ID]; !ok {
			continue
		}
		status := ""
		if _, ok := running[chat.ID]; ok {
			status = "running"
		}
		agents = append(agents, withChildren(apiActiveAgentNode{
			Kind:       "chat",
			ID:         chat.ID,
			Title:      chat.Title,
			Status:     status,
			ProjectID:  project.ID,
			RootChatID: chat.ID,
		}, children))
		seen[chat.ID] = struct{}{}
	}
	for chatID := range shownChats {
		if _, ok := seen[chatID]; ok {
			continue
		}
		status := ""
		if _, ok := running[chatID]; ok {
			status = "running"
		}
		title := chatTitles[chatID]
		if title == "" {
			title = "Untitled chat"
		}
		agents = append(agents, withChildren(apiActiveAgentNode{
			Kind:       "chat",
			ID:         chatID,
			Title:      title,
			Status:     status,
			ProjectID:  project.ID,
			RootChatID: chatID,
		}, children))
	}
	for _, orphan := range orphans {
		agents = append(agents, withChildren(orphan, children))
	}
	jobs, _ := research.GlobalManager().List(project.ID)
	for _, job := range jobs {
		if job.Status != research.StatusRunning {
			continue
		}
		agents = append(agents, apiActiveAgentNode{
			Kind: "research", ID: job.ID, Title: job.Title, Status: job.Status,
			Phase: job.Phase, Task: job.Question, Intent: job.Question,
			ProjectID: project.ID, ParentChatID: job.ParentChatID,
			RootChatID: rootChatID(job.ParentChatID, chatTitles, subByID), Model: job.Stats.Model,
		})
	}
	for i := range agents {
		enrichActiveAgent(&agents[i])
	}
	return agents
}

func activeAgentChatSummaries(projectID string, chatIDs map[string]struct{}, existing []apiChatSummary) []apiChatSummary {
	titles := make(map[string]apiChatSummary, len(existing))
	for _, chat := range existing {
		titles[chat.ID] = chat
	}
	chats := make([]apiChatSummary, 0, len(chatIDs))
	for chatID := range chatIDs {
		if chat, ok := titles[chatID]; ok {
			chats = append(chats, chat)
			continue
		}
		chat := apiChatSummary{ID: chatID, Title: "Untitled chat"}
		if sess, err := chatstore.ReadSessionView(projectID, chatID); err == nil && sess != nil {
			chat.Title = strings.TrimSpace(sess.Title)
			if chat.Title == "" {
				chat.Title = "Untitled chat"
			}
			chat.LastMessageAt = chatstore.SessionActivityTime(sess)
		}
		chats = append(chats, chat)
	}
	sort.SliceStable(chats, func(i, j int) bool {
		return chats[i].LastMessageAt.After(chats[j].LastMessageAt)
	})
	return chats
}

func withChildren(node apiActiveAgentNode, children map[string][]apiActiveAgentNode) apiActiveAgentNode {
	direct := children[node.ID]
	if len(direct) == 0 {
		return node
	}
	nested := make([]apiActiveAgentNode, 0, len(direct))
	for _, child := range direct {
		nested = append(nested, withChildren(child, children))
	}
	node.Children = nested
	return node
}

func subagentNode(projectID string, sub *chatstore.SubSession, chatTitles map[string]string, subByID map[string]*chatstore.SubSession) apiActiveAgentNode {
	depth, parent := subagentHierarchy(projectID, sub)
	return apiActiveAgentNode{
		SubagentDepth:    depth,
		ParentSubchatID:  parent,
		Kind:             "subagent",
		ID:               sub.ID,
		Title:            subSessionTitle(sub),
		Status:           strings.TrimSpace(sub.Status),
		Task:             subSessionTask(sub),
		ProjectID:        projectID,
		ParentChatID:     strings.TrimSpace(sub.ParentChatID),
		ParentToolCallID: strings.TrimSpace(sub.ParentToolCallID),
		RootChatID:       rootChatID(sub.ParentChatID, chatTitles, subByID),
	}
}

func rootChatID(parentID string, chatTitles map[string]string, subByID map[string]*chatstore.SubSession) string {
	seen := make(map[string]struct{})
	current := strings.TrimSpace(parentID)
	for current != "" {
		if _, loop := seen[current]; loop {
			return current
		}
		seen[current] = struct{}{}
		if _, isChat := chatTitles[current]; isChat {
			return current
		}
		sub := subByID[current]
		if sub == nil {
			return current
		}
		current = strings.TrimSpace(sub.ParentChatID)
	}
	return ""
}

func liveSubagentStatus(status string) bool {
	return chatstore.SubSessionRunning(status)
}

func subSessionTitle(sub *chatstore.SubSession) string {
	if title := strings.TrimSpace(sub.Title); title != "" {
		return title
	}
	if task := subSessionTask(sub); task != "" {
		return task
	}
	return "Subagent"
}

func subSessionTask(sub *chatstore.SubSession) string {
	for _, message := range sub.Messages {
		if message.Role == "user" {
			if task := strings.TrimSpace(message.Content); task != "" {
				return task
			}
		}
	}
	return ""
}

func enrichActiveAgent(node *apiActiveAgentNode) {
	var messages []chatstore.Message
	if node.Kind == "research" {
		return
	}
	if node.Kind == "subagent" {
		if sub, err := chatstore.FindSubSessionByID(node.ProjectID, node.ID); err == nil && sub != nil {
			node.Model, node.Provider, node.Reasoning, node.Fast = sub.RoleModel, cmp.Or(sub.RoleProvider, sub.Provider), sub.ReasoningEffort, sub.FastMode
			messages = sub.Messages
		}
	} else if sess, err := chatstore.ReadSessionView(node.ProjectID, node.ID); err == nil && sess != nil {
		messages = sess.Messages
	}
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if node.Model == "" && m.Model != "" {
			node.Model = m.Model
			node.Reasoning = m.ReasoningEffort
			node.Fast = m.FastMode
		}
		if node.Intent == "" {
			for j := len(m.ToolCalls) - 1; j >= 0; j-- {
				var args struct {
					Intent string `json:"intent"`
				}
				if json.Unmarshal([]byte(m.ToolCalls[j].Arguments), &args) == nil && strings.TrimSpace(args.Intent) != "" {
					node.Intent = args.Intent
					break
				}
			}
			if node.Intent == "" && m.Role == "user" {
				node.Intent = m.Content
			}
		}
	}
	if node.Intent == "" {
		node.Intent = node.Title
	}
	for i := range node.Children {
		enrichActiveAgent(&node.Children[i])
	}
}

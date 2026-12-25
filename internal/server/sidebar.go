package server

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
)

func (a *chatAPI) loadProjectSidebarData(limit int) (apiProjectSidebar, error) {
	mapPath, err := paths.ProjectsMapPath()
	if err != nil {
		return apiProjectSidebar{}, err
	}
	projectMap, err := project.LoadMap(mapPath)
	if err != nil {
		return apiProjectSidebar{}, err
	}
	cfg, _ := config.LoadOptional()
	projects := make([]apiProject, 0, len(projectMap))
	for root, id := range projectMap {
		if !safeProjectID(id) {
			continue
		}
		info, infoErr := a.projectInfo(root, id, limit, cfg)
		if infoErr != nil {
			return apiProjectSidebar{}, infoErr
		}
		projects = append(projects, info)
	}
	sort.SliceStable(projects, func(i, j int) bool {
		left := projectLastActivity(projects[i])
		right := projectLastActivity(projects[j])
		return left.After(right) || (left.Equal(right) && projects[i].Name < projects[j].Name)
	})
	reasoning := "none"
	userName := ""
	if cfg != nil {
		userName = cfg.UserName
		if normalized, parseErr := config.ParseReasoningEffortToken(cfg.ReasoningEffort); parseErr == nil {
			reasoning = normalized
		}
	}
	fastMode := true
	if cfg != nil {
		fastMode = cfg.EffectiveFastMode()
	}
	return apiProjectSidebar{FastMode: fastMode, Projects: projects, ReasoningEffort: reasoning, SidebarVersion: cfg.EffectiveSidebarVersion(), UserName: config.ResolveUserName(userName)}, nil
}

func (a *chatAPI) projectInfo(root, id string, completedLimit int, cfg *config.Root) (apiProject, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return apiProject{}, err
	}
	pinned, err := readChatPins(context.Background(), home, id)
	if err != nil {
		return apiProject{}, err
	}
	marks, err := readCompletionMarks(context.Background(), home, id)
	if err != nil {
		return apiProject{}, err
	}
	now := time.Now()
	options := chatstore.SidebarOptions{Pinned: pinned, CompletedLimit: completedLimit}
	if cfg.EffectiveSidebarVersion() == config.SidebarVersionInbox {
		options.Completed = func(session *chatstore.Session) bool {
			return chatCompleted(session, marks, now, cfg.ChatCompletionAge())
		}
	}
	summaries, err := chatstore.ListSidebarSummaries(id, options)
	if err != nil {
		return apiProject{}, err
	}
	chats := make([]apiChatSummary, 0, len(summaries.Active)+len(summaries.Completed))
	for index, sess := range slices.Concat(summaries.Active, summaries.Completed) {
		last := sidebarChatSentTime(sess)
		title := strings.TrimSpace(sess.Title)
		if title == "" {
			title = "Untitled chat"
		}
		chats = append(chats, apiChatSummary{Completed: index >= len(summaries.Active), ID: sess.ID, LastMessageAt: last, Title: title})
	}
	count := len(summaries.Active) + summaries.CompletedCount
	var user, reasoning, response int64
	if total, u, r, resp, statsErr := chatstore.ProjectWelcomeStats(id); statsErr == nil {
		count, user, reasoning, response = max(total, count), u, r, resp
	}
	name := filepath.Base(filepath.Clean(root))
	if home, homeErr := os.UserHomeDir(); homeErr == nil && filepath.Clean(root) == filepath.Clean(home) {
		name = "Home"
	}
	state, err := database.ReadFolderState(context.Background(), home, id, "chats")
	if err != nil {
		return apiProject{}, err
	}
	return apiProject{
		ChatsCollapsed: state != nil && state.RootCollapsed,
		Chats:          chats,
		PinnedChats:    pinned,
		ID:             id,
		Name:           name,
		Path:           root,
		ChatCount:      count,
		CompletedCount: summaries.CompletedCount,
		TokenStats:     apiTokenStats{User: user, Reasoning: reasoning, Response: response, Total: user + reasoning + response},
	}, nil
}

// Sidebar order follows user sends, never assistant output or run completion.
func sidebarChatSentTime(sess *chatstore.Session) time.Time {
	if !sess.LastUserMessageAt.IsZero() {
		return sess.LastUserMessageAt
	}
	latest := sess.CreatedAt
	for _, message := range sess.Messages {
		if message.Role == "user" && message.CreatedAt.After(latest) {
			latest = message.CreatedAt
		}
	}
	return latest
}

func projectLastActivity(p apiProject) time.Time {
	var latest time.Time
	for _, chat := range p.Chats {
		if chat.LastMessageAt.After(latest) {
			latest = chat.LastMessageAt
		}
	}
	return latest
}

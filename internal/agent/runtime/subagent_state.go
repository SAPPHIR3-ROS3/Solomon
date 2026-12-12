package agentruntime

import (
	"context"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/subagent"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

type NestedRunConfig struct {
	savedTarget      bool
	ParentSubchatID  string
	Depth            int
	SysPromptPath    string
	Task             string
	ResumeID         string
	Interrupt        bool
	RunInBackground  bool
	ReasoningEffort  string
	ParentChatID     string
	ParentToolCallID string
	ToolCall         chatstore.ToolCall
	SpawnTime        time.Time
	Origin           string
	ProjectHex       string
	SysPrompt        string
	RoleProvider     string
	RoleModel        string
}

type NestedRunResult struct {
	Output    string
	SubchatID string
	Status    string
}

type activeNestedState struct {
	subchatID    string
	origin       string
	parentChatID string
	projectHex   string
}

var (
	subagentRuns         = subagent.NewRegistry()
	activeUserSessionsMu sync.Mutex
	activeUserSessions   int
)

func StopChatSubagents(ctx context.Context, projectID, chatID string) error {
	return subagentRuns.StopChat(ctx, projectID, chatID)
}

func registerActiveUserSession() {
	activeUserSessionsMu.Lock()
	activeUserSessions++
	activeUserSessionsMu.Unlock()
}

func unregisterActiveUserSession() {
	activeUserSessionsMu.Lock()
	if activeUserSessions > 0 {
		activeUserSessions--
	}
	activeUserSessionsMu.Unlock()
}

func hasActiveUserSession() bool {
	activeUserSessionsMu.Lock()
	n := activeUserSessions
	activeUserSessionsMu.Unlock()
	return n > 0
}

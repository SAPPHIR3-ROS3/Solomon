package toolenv

import (
	"context"
	"encoding/json"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/filelocks"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/cloak"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/filechanges"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooling"
	"os"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	solomonmcp "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/research"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/search"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webfetch"
)

type SubagentRequest struct {
	SysPromptPath   string
	SysPrompt       string
	Task            string
	Resume          string
	Interrupt       bool
	RunInBackground bool
	ReasoningEffort string
	RoleProvider    string
	RoleModel       string
	ToolCall        chatstore.ToolCall
}

type SubagentResponse struct {
	Output    string
	SubchatID string
	Status    string
}

type Env struct {
	Agent                                filelocks.Agent
	Launcher                             filelocks.Agent
	Inbox                                *runs.Inbox
	InBackground                         func() bool
	CheckpointRecordLateEdit             func(kind, path, renameTo string, content []byte)
	DeferredToolStart                    func(tooling.Invocation)
	DeferredToolResult                   func(tooling.Invocation, json.RawMessage, error)
	WatchProcessChanges                  func()
	RecordFileChanges                    func([]filechanges.Change, []filechanges.Commit)
	FileChangesError                     func(error)
	ChatID                               string
	CurrentChatID                        func() string
	RunsChatID                           func() string
	ProjHex                              string
	ProjRoot                             string
	FileAccess                           string
	AllowedPaths                         []string
	OpenToolSpill                        func(string) (*os.File, error)
	Cfg                                  *config.Root
	ActiveServerSettings                 func() map[string]any
	ReloadSettings                       func(context.Context, *config.Root) error
	MCP                                  *solomonmcp.Manager
	Cloak                                *cloak.Client
	WebSearch                            search.Engine
	WebFetch                             webfetch.Fetcher
	UseSecret                            func(reference string, use func([]byte) error) error
	RequestSecret                        func(ctx context.Context, label, reason string) (reference string, expires time.Time, err error)
	RunNested                            func(ctx context.Context, body string) (string, error)
	RunNestedWithSystem                  func(ctx context.Context, sys, task string) (string, error)
	RunSubagent                          func(ctx context.Context, req SubagentRequest) (SubagentResponse, error)
	ParentToolCallID                     string
	ParentToolName                       string
	SetMode                              func(string)
	CurrentMode                          func() string
	CheckpointStageProjAbs               func(path string)
	CheckpointBeforeProjAbs              func(path string)
	CheckpointBaseline                   func(path string, content []byte, mode os.FileMode)
	CheckpointRecordEdit                 func(kind, path, renameTo string, content []byte)
	CheckpointCpSeq                      func() int
	AllowDeferredTools                   bool
	SwitchModeCountdown                  func(ctx context.Context, target string) (cancelled bool, err error)
	ActivateInstructionsFromAbsPath      func(absPath string)
	ActivateInstructionsFromShellCommand func(command string)
	MergeInstructionBlock                func(customSys string) (string, error)

	StartResearch  func(ctx context.Context, query, category string) (research.JobRecord, error)
	ResearchStatus func(jobID string) (research.JobRecord, error)

	PlanningActive      func() bool
	ActivePlanName      func() string
	SetPlanningActive   func(planName string)
	SetPlanImplementing func(bool)
}

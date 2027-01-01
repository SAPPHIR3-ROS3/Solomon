package agentruntime

import (
	"solomon/internal/usage"
	"solomon/internal/webaccess"

	readline "github.com/chzyer/readline"
	"github.com/openai/openai-go/v3"
	"io"
	"solomon/internal/agent/cievents"
	"solomon/internal/agent/runs"
	"solomon/internal/atmention"
	"solomon/internal/chatstore"
	"solomon/internal/checkpoint/staging"
	"solomon/internal/cloak"
	"solomon/internal/config"
	"solomon/internal/instructions"
	"solomon/internal/llm"
	solomonmcp "solomon/internal/mcp"
	"solomon/internal/search"
	"solomon/internal/secretrequest"
	"solomon/internal/tooloutput"
	"solomon/internal/updater"
	"solomon/internal/webfetch"
	"sync"
)

type Runtime struct {
	ActiveServerSettings func() map[string]any
	commandOnly          bool
	subagentCompletions  runs.Inbox
	postedMessageSeq     int
	lostShellsChat       string
	processWatch         processWatch

	RL *readline.Instance

	Client  openai.Client
	Backend llm.CompletionBackend
	Model   string
	Cfg     *config.Root
	Prov    *config.Provider

	ProjHex      string
	ProjRoot     string
	NoColor      bool
	FileAccess   string
	WebAccess    string
	ApproveWeb   webaccess.Approver
	Usage        string
	ApproveUsage usage.Approver
	AskSecret    secretrequest.Asker

	Mode string

	Session *chatstore.Session

	CompactionThresholdTokens int64

	EphemeralSession bool

	chatPersistMu              sync.Mutex
	mainMessagesSynced         bool
	deferredTitleScheduleMu    sync.Mutex
	deferredTitleWorkerRunning bool
	sessionFileCreated         bool
	replInputPrefillMu         sync.Mutex
	replInputPrefill           string

	Out io.Writer

	MCP         *solomonmcp.Manager
	Cloak       *cloak.Client
	CloakShared bool
	WebSearch   search.Engine
	WebFetch    webfetch.Fetcher

	sandboxRetained bool

	ReplShellFirst bool

	EventSink       cievents.Sink
	FailOnToolError bool

	Surface string

	OnUsage       func(usage llm.UsageStats, main bool)
	SaveSettings  func(*config.Root) error
	HostPersisted bool
	KeepRuns      bool
	RunsChat      string

	LastFinishReason string
	ciPrompt         string
	ciTurn           int
	ciToolErr        bool
	ciFinalContent   string

	ToolOut *tooloutput.Service

	checkpointMu        sync.Mutex
	currentToolCpSeq    int
	stagingCache        *staging.Store
	stagingCacheSession string

	Instructions *instructions.Loader

	providerReady chan struct{}

	updateMu       sync.Mutex
	updateChecked  bool
	updateNotice   *updater.Notice
	updateCheckErr error
	helperUpdate   string

	pendingUpdateTag string

	atSkipMu     sync.Mutex
	atSkipNotify *atmention.Notifier
	atSkipShown  bool

	pendingSpawnMu sync.Mutex
	roleBackends   roleBackendCache

	replSessFileLock   *chatstore.SessionFileLock
	replSessFileLockID string
}

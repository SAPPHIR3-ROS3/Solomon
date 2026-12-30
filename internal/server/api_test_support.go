package server

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/cievents"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/customization"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/sourcebuild"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/updater"
)

func ConcurrentChatRunSequencesForTest(emitters, perEmitter int) []int64 {
	run := newChatRun(context.Background())
	defer run.cancel()
	_, events, _, unsubscribe := run.subscribe(run.ctx, 0)
	defer unsubscribe()
	for range emitters {
		go func() {
			for range perEmitter {
				run.Emit(cievents.Event{"type": "tool_start"})
			}
		}()
	}
	sequences := make([]int64, 0, emitters*perEmitter)
	for range emitters * perEmitter {
		event := <-events
		sequence, _ := event["seq"].(int64)
		sequences = append(sequences, sequence)
	}
	return sequences
}

func ChatRunEventsForTest(events ...cievents.Event) []cievents.Event {
	run := newChatRun(context.Background())
	defer run.cancel()
	for _, event := range events {
		run.Emit(event)
	}
	return run.events
}

type DevelopmentFrontendForTest struct{ frontend *developmentFrontend }

func NewDevelopmentFrontendForTest(state State, handler http.Handler) *DevelopmentFrontendForTest {
	return &DevelopmentFrontendForTest{frontend: &developmentFrontend{state: state, handler: handler}}
}

func (d *DevelopmentFrontendForTest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.frontend.ServeHTTP(w, r)
}
func (d *DevelopmentFrontendForTest) Change(ctx context.Context, mode, directory string) (State, error) {
	return d.frontend.change(ctx, mode, directory)
}
func (d *DevelopmentFrontendForTest) Snapshot() State                { return d.frontend.snapshot() }
func (d *DevelopmentFrontendForTest) Close()                         { d.frontend.close() }
func ExportGUISourcesForTest() (string, error)                       { return exportGUISources() }
func StartViteForTest(directory string) (*url.URL, *exec.Cmd, error) { return startVite(directory) }
func StopViteForTest(command *exec.Cmd)                              { stopManagedProcess(command) }

// ViteCommandForTest exposes the dev launcher without starting the daemon.
func ViteCommandForTest(directory string, port int) *exec.Cmd {
	return viteCommand(directory, port)
}

// GlobalAgentsHandlerForTest exposes the handler to tests in test/.
func GlobalAgentsHandlerForTest() http.HandlerFunc {
	return customization.New().HandleGlobalAgents
}

// UpdateAPIForTest provides controlled dependencies and synchronized state access
// for the external update API tests.
type UpdateAPIForTest struct{ api *updateAPI }

func NewUpdateAPIForTest(ctx context.Context, build State) *UpdateAPIForTest {
	return &UpdateAPIForTest{api: newUpdateAPI(ctx, build)}
}

func (a *UpdateAPIForTest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.api.handle(w, r)
}

func (a *UpdateAPIForTest) SetCheck(check func(context.Context) updater.CheckResult) {
	a.api.check = check
}

func (a *UpdateAPIForTest) SetReplace(replace func(context.Context) updater.CheckResult) {
	a.api.replace = replace
}

func (a *UpdateAPIForTest) SetPrepare(prepare func(context.Context, string, io.Writer) (string, string, error)) {
	a.api.prepare = prepare
}

func (a *UpdateAPIForTest) SetLaunch(launch func(string, string, string) error) {
	a.api.launch = launch
}

// SetHelper updates the helper served by helper together with Solomon.
func (a *UpdateAPIForTest) SetHelper(helper *HelperUpdateAPIForTest) { a.api.helper = helper.api }

func (a *UpdateAPIForTest) Status() (phase, message string) {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	return a.api.status.Phase, a.api.status.Error
}

func (a *UpdateAPIForTest) SetAutomation(settings func() config.UpdateSettings, busy func() bool) {
	a.api.automation.settings, a.api.automation.busy = settings, busy
}

func (a *UpdateAPIForTest) Advance() { a.api.advance() }

func (a *UpdateAPIForTest) SetStatus(phase, latest, staged string) {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	a.api.status.Phase, a.api.status.Latest = phase, latest
	a.api.staged = staged
	a.api.checked = time.Now()
}

// TailscaleMagicDNSAddressForTest exposes status parsing to tests in test/.
func TailscaleMagicDNSAddressForTest(addresses []ReachableAddress, port int, data []byte) (ReachableAddress, bool) {
	return tailscaleMagicDNSAddress(addresses, port, data)
}

func NotificationsHandlerForTest() http.HandlerFunc { return handleNotifications }

func UnknownEndpointHandlerForTest() http.HandlerFunc { return handleUnknownEndpoint }

func ReportHandlerForTest() http.HandlerFunc { return handleReport }

func SlashChatOutputForTest(output string) string { return slashChatOutput(output) }

type ChatMessageSnapshotForTest struct {
	WorkedFor       float64
	ReasoningEffort string
	HasStats        bool
}

func ChatMessageFromSessionForTest(projectID, ownerID string, message chatstore.Message, source []chatstore.Message, index int, imageFiles map[int]string, runActive bool, id string) (ChatMessageSnapshotForTest, bool) {
	value, visible := apiMessageFromSession(projectID, ownerID, message, source, index, imageFiles, runActive, id, messageContextEstimator(source))
	snapshot := ChatMessageSnapshotForTest{WorkedFor: value.WorkedFor}
	if value.Stats != nil {
		snapshot.HasStats = true
		snapshot.ReasoningEffort = value.Stats.ReasoningEffort
	}
	return snapshot, visible
}

func MessageToolWallSecondsForTest(message chatstore.Message, source []chatstore.Message, index int) float64 {
	return messageToolWallSeconds(message, source, index)
}

// BackgroundAPIForTest allows power-management tests to use fake inhibitors.
type BackgroundAPIForTest struct{ api *backgroundAPI }

func NewBackgroundAPIForTest(acquire func() (func(), error), save func(bool) error) *BackgroundAPIForTest {
	return &BackgroundAPIForTest{api: &backgroundAPI{acquire: acquire, save: save}}
}

func (a *BackgroundAPIForTest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.api.handle(w, r)
}

func (a *BackgroundAPIForTest) Close() { a.api.close() }

func (a *BackgroundAPIForTest) Enabled() bool {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	return a.api.release != nil
}

// HandleSourceRebuildForTest serves /__solomon/rebuild.
func HandleSourceRebuildForTest(w http.ResponseWriter, r *http.Request) { handleSourceRebuild(w, r) }

// SetSourceRebuildLauncherForTest replaces the detached coordinator launch.
func SetSourceRebuildLauncherForTest(launch func(sourcebuild.Options) (sourcebuild.Status, error)) func() {
	previous := launchSourceRebuild
	launchSourceRebuild = launch
	return func() { launchSourceRebuild = previous }
}

type HelperUpdateAPIForTest struct{ api *helperUpdateAPI }

func NewHelperUpdateAPIForTest(ctx context.Context, check func(context.Context) (install.Status, error), download func(context.Context, install.Release, func(int64, int64)) (string, error), installStaged func(context.Context, string, install.Release) error, automatic func() bool) *HelperUpdateAPIForTest {
	api := newHelperUpdateAPI(ctx)
	api.check, api.download, api.install, api.automatic = check, download, installStaged, automatic
	return &HelperUpdateAPIForTest{api: api}
}

func (a *HelperUpdateAPIForTest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.api.handle(w, r)
}

func (a *HelperUpdateAPIForTest) Phase() string {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	return a.api.status.Phase
}

func (a *HelperUpdateAPIForTest) SetLocalProcess(local bool) {
	a.api.localProcess = func(*http.Request) bool { return local }
}

func (a *HelperUpdateAPIForTest) Close() { a.api.close() }

func (a *HelperUpdateAPIForTest) ExpireCheckForTest() {
	a.api.mu.Lock()
	defer a.api.mu.Unlock()
	a.api.checked = time.Time{}
}

func GitStatusForTest(root string) (apiProjectGitStatus, error)    { return gitStatus(root) }
func GitBranchesForTest(root string) (apiProjectBranches, error)   { return gitBranches(root) }
func GitHistoryForTest(root string) (apiProjectGitHistory, error)  { return gitHistory(root) }
func GitWorktreesForTest(root string) (apiProjectWorktrees, error) { return gitWorktrees(root) }
func WriteGitReadErrorForTest(w http.ResponseWriter, err error)    { writeGitReadError(w, err) }

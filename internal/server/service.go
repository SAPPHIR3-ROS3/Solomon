package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agentpermissions"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memoryprofile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/clone"
	"github.com/gofrs/flock"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type State struct {
	PIDIdentity  string             `json:"pid_identity,omitempty"`
	ViteIdentity string             `json:"vite_identity,omitempty"`
	Home         string             `json:"home,omitempty"`
	PID          int                `json:"pid"`
	URL          string             `json:"url"`
	LocalURL     string             `json:"localhost_url"`
	Addresses    []ReachableAddress `json:"addresses,omitempty"`
	StartedAt    time.Time          `json:"started_at"`
	Version      string             `json:"version"`
	Commit       string             `json:"commit,omitempty"`
	CommitTime   time.Time          `json:"commit_time,omitempty"`
	SourceTree   string             `json:"source_tree,omitempty"`
	Mode         string             `json:"mode"`
	Vite         string             `json:"vite"`
	ViteURL      string             `json:"vite_url,omitempty"`
	VitePID      int                `json:"vite_pid,omitempty"`
	DevDir       string             `json:"dev_directory,omitempty"`
	GOOS         string             `json:"goos"`
	GoVersion    string             `json:"go_version"`
}

type ReachableAddress struct {
	Kind      string `json:"kind"`
	Interface string `json:"interface,omitempty"`
	URL       string `json:"url"`
}

type Options struct {
	Mode       string
	DevDir     string
	ListenAddr string
}

type Health struct {
	OK      bool      `json:"ok"`
	Server  State     `json:"server"`
	Now     time.Time `json:"now"`
	Uptime  string    `json:"uptime"`
	API     string    `json:"api"`
	GUI     string    `json:"gui"`
	Workers string    `json:"workers"`
}

func StatePath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "run", "server", "state.json"), nil
}

func LogPath() (string, error) {
	home, err := paths.SolomonHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "logs", "server", "server.log"), nil
}

func LoadState() (State, error) {
	path, err := StatePath()
	if err != nil {
		return State{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, fmt.Errorf("read server state: %w", err)
	}
	return state, nil
}

func SaveState(state State) error {
	path, err := StatePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".state-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func ClearState() error {
	path, err := StatePath()
	if err != nil {
		return err
	}
	_ = os.Remove(path + ".tmp")
	var removeErr error
	for attempt := 0; attempt < 20; attempt++ {
		removeErr = os.Remove(path)
		if removeErr == nil || errors.Is(removeErr, os.ErrNotExist) {
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	return removeErr
}

func Run(ctx context.Context, options Options) error {
	if _, err := paths.EnsureGlobalAgentsPath(); err != nil {
		return err
	}
	home, err := paths.SolomonHome()
	if err != nil {
		return err
	}
	home, err = filepath.Abs(home)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(home, "run", "server"), 0o700); err != nil {
		return err
	}
	lock := flock.New(filepath.Join(home, "run", "server", "daemon.lock"))
	locked, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("a Solomon daemon already owns %s", home)
	}
	defer lock.Close()
	profileCtx, stopProfile := context.WithCancel(ctx)
	defer stopProfile()
	memoryprofile.Default = memoryprofile.New(home)
	go memoryprofile.Default.Run(profileCtx)
	// Only recover children whose creation identity still matches the saved PID.
	if previous, err := LoadState(); err == nil && previous.VitePID > 1 && previous.ViteIdentity != "" && processidentity.Read(previous.VitePID) == previous.ViteIdentity {
		killManagedTree(previous.VitePID)
	}
	mode := options.Mode
	if mode == "" {
		mode = "normal"
	}
	listenAddr, err := resolveListenAddr(options)
	if err != nil {
		return err
	}
	listener, err := listenWithFallback(ctx, listenAddr)
	if err != nil {
		return err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	addresses := reachableAddresses(listener.Addr().(*net.TCPAddr), port)
	state := State{
		Home:        home,
		PID:         os.Getpid(),
		PIDIdentity: processidentity.Read(os.Getpid()),
		URL:         "http://127.0.0.1:" + strconv.Itoa(port),
		LocalURL:    "http://localhost:" + strconv.Itoa(port),
		Addresses:   addresses,
		StartedAt:   time.Now().UTC(),
		Version:     commands.LocalVersionString(),
		Commit:      commands.BuildCommit(),
		CommitTime:  commands.BuildCommitTime(),
		SourceTree:  commands.BuildSourceTree(),
		Mode:        mode,
		Vite:        "stopped",
		GOOS:        runtime.GOOS,
		GoVersion:   runtime.Version(),
	}
	var vite *exec.Cmd
	var proxy *httputil.ReverseProxy
	if mode == "dev" {
		viteURL, command, err := startVite(options.DevDir)
		if err != nil {
			_ = listener.Close()
			return err
		}
		vite = command
		state.Vite = "running"
		state.ViteURL = viteURL.String()
		state.VitePID = managedVitePID(command)
		state.ViteIdentity = processidentity.Read(state.VitePID)
		state.DevDir = options.DevDir
		proxy = httputil.NewSingleHostReverseProxy(viteURL)
	}
	frontend := &developmentFrontend{state: state, process: vite}
	if proxy != nil {
		frontend.handler = proxy
	} else if guibundle.Ready() {
		frontend.handler = productionFrontend()
	}
	defer frontend.close()
	if err := SaveState(state); err != nil {
		_ = listener.Close()
		return err
	}
	fmt.Fprintf(os.Stderr, "solomon server started url=%s pid=%d mode=%s vite=%s\n", state.URL, state.PID, state.Mode, state.Vite)
	defer func() {
		fmt.Fprintln(os.Stderr, "solomon server stopped")
		if current, err := LoadState(); err == nil && current.PID == state.PID && current.StartedAt.Equal(state.StartedAt) {
			_ = ClearState()
		}
	}()

	serviceCtx, cancelService := context.WithCancelCause(ctx)
	defer cancelService(nil)
	go chatstore.RunChatMigration(serviceCtx)
	go database.RunArtifactCollection(serviceCtx, home)
	frontend.ctx = serviceCtx
	terminalManager := newTerminalManager(serviceCtx.Done())
	defer terminalManager.CloseAll()
	terminalAPI := newTerminalAPI(terminalManager)
	httpServer := &http.Server{BaseContext: func(net.Listener) context.Context { return serviceCtx }}
	mux := http.NewServeMux()
	mux.HandleFunc("/__solomon/development", frontend.handle)
	background := newBackgroundAPI()
	defer background.close()
	mux.HandleFunc("/__solomon/background", background.handle)
	guiStatus := "not configured"
	if guibundle.Ready() {
		guiStatus = "ready"
	}
	chatAPI := newChatAPI(serviceCtx)
	chatAPI.ActiveServerSettings = func() map[string]any {
		current := frontend.snapshot()
		return map[string]any{"server_port": port, "server.dev_mode": current.Mode == "dev", "server.dev_directory": current.DevDir}
	}
	defer chatAPI.browsers.Close()
	projectAPI := newProjectAPI()
	customizationAPI := newCustomizationAPI()
	modelAPI := newModelAPI()
	updateAPI := newUpdateAPI(serviceCtx, state)
	defer updateAPI.close()
	mux.HandleFunc("/__solomon/update", updateAPI.handle)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		current := frontend.snapshot()
		currentGUI := guiStatus
		if current.Mode == "dev" {
			currentGUI = "ready"
			if current.Vite != "running" {
				currentGUI = "unavailable"
			}
		}
		writeJSON(w, http.StatusOK, Health{
			OK: true, Server: current, Now: time.Now().UTC(), Uptime: time.Since(state.StartedAt).Round(time.Second).String(),
			API: "ready", GUI: currentGUI, Workers: "ready",
		})
	})
	mux.HandleFunc("POST /_solomon/stop", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusAccepted, map[string]bool{"stopping": true})
		cancelService(errors.New("stop requested via daemon API"))
	})
	mux.HandleFunc("GET /__solomon/notifications", handleNotifications)
	mux.HandleFunc("POST /__solomon/report", handleReport)
	mux.HandleFunc("POST /__solomon/client-diagnostics", handleClientDiagnostic)
	mux.HandleFunc("GET /__solomon/memory", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, memoryprofile.Default.Report())
	})
	mux.HandleFunc(chatAPIPath, chatAPI.handleProjects)
	mux.HandleFunc(chatAPIPath+"/", func(w http.ResponseWriter, r *http.Request) {
		if chatAPI.handlesProjectRoute(r.URL.Path) {
			chatAPI.handleProjectRoute(w, r)
			return
		}
		if projectAPI.handlesProjectRoute(r.URL.Path) {
			projectAPI.handleProjectRoute(w, r)
			return
		}
		if frontend.snapshot().Mode == "dev" {
			frontend.ServeHTTP(w, r)
			return
		}
		writeAPIError(w, http.StatusNotFound, os.ErrNotExist)
	})
	mux.HandleFunc("/__solomon/format-go", handleFormatGo)
	mux.HandleFunc("/__solomon/fast-mode", chatAPI.handleFastMode)
	mux.HandleFunc("/__solomon/commands", func(w http.ResponseWriter, r *http.Request) {
		root, _ := os.UserHomeDir()
		chatAPI.handleProjectCommand(w, r, "", root)
	})
	mux.HandleFunc("/__solomon/slash-commands", func(w http.ResponseWriter, r *http.Request) {
		root, _ := os.UserHomeDir()
		chatAPI.handleProjectSlashCommands(w, r, "", root)
	})
	mux.HandleFunc("/__solomon/home-directories", projectAPI.handleHomeDirectoryEntries)
	mux.HandleFunc("/__solomon/git-clone", clone.Handle)
	mux.HandleFunc("/__solomon/filesystem-directories", projectAPI.handleFilesystemDirectoryEntries)
	mux.HandleFunc("/__solomon/home-git-branches", projectAPI.handleHomeBranches)
	mux.HandleFunc("/__solomon/home-git-worktrees", projectAPI.handleHomeWorktrees)
	mux.HandleFunc("/__solomon/home-git-checkout", projectAPI.handleHomeCheckout)
	mux.HandleFunc("/__solomon/user-name", projectAPI.handleUserName)
	mux.HandleFunc("/__solomon/reasoning-effort", projectAPI.handleReasoningEffort)
	mux.HandleFunc("/__solomon/rules", customizationAPI.handleRules)
	mux.HandleFunc("/__solomon/rules/reorder", customizationAPI.handleReorderRules)
	mux.HandleFunc("/__solomon/rules/update", customizationAPI.handleUpdateRule)
	mux.HandleFunc("/__solomon/rules/delete", customizationAPI.handleDeleteRule)
	mux.HandleFunc("/__solomon/skills", customizationAPI.handleSkills)
	mux.HandleFunc("/__solomon/mcps", customizationAPI.handleMCPs)
	mux.HandleFunc("/__solomon/active-agents", chatAPI.handleActiveAgents)
	mux.HandleFunc("/__solomon/subagents", customizationAPI.handleSubagents)
	mux.HandleFunc("/__solomon/subagents/update", customizationAPI.handleUpdateSubagent)
	mux.HandleFunc("/__solomon/subagents/delete", customizationAPI.handleDeleteSubagent)
	mux.HandleFunc("/__solomon/roles-table", customizationAPI.handleRolesTable)
	mux.HandleFunc("/__solomon/promptTemplates", customizationAPI.handlePromptTemplates)
	mux.HandleFunc("/__solomon/promptTemplate", customizationAPI.handlePromptTemplate)
	mux.HandleFunc("/__solomon/promptTemplates/update", customizationAPI.handleUpdatePromptTemplate)
	mux.HandleFunc("/__solomon/promptTemplates/reset", customizationAPI.handleResetPromptTemplate)
	mux.HandleFunc("/__solomon/globalAgents", customizationAPI.handleGlobalAgents)
	mux.HandleFunc("/__solomon/gui-settings", handleGUISettings)
	mux.HandleFunc("GET /__solomon/worktree-directory", handleWorktreeDirectory)
	mux.HandleFunc("PATCH /__solomon/worktree-directory", handleWorktreeDirectory)
	mux.HandleFunc("/__solomon/network-interfaces", handleNetworkInterfaces)
	removeWebApprovalToken, err := chatAPI.registerWebAccess(mux)
	if err != nil {
		_ = listener.Close()
		return err
	}
	defer removeWebApprovalToken()
	mux.HandleFunc("GET /__solomon/agent-permissions/release-verification", handleAgentPermissionReleaseVerification)
	mux.HandleFunc("GET /__solomon/agent-permissions", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, agentpermissions.Active())
	})
	mux.HandleFunc("GET /__solomon/device-links", HandleDeviceLinks)
	mux.HandleFunc("PATCH /__solomon/device-links", HandleDeviceLinks)
	mux.HandleFunc("/__solomon/programming-languages", handleProgrammingLanguages)
	mux.HandleFunc("/__solomon/language-document", handleLanguageDocument)
	mux.HandleFunc("/__solomon/language-server", languageServerHandler(serviceCtx))
	mux.HandleFunc("/__solomon/models", modelAPI.handleCatalog)
	mux.HandleFunc("/__solomon/current-model", modelAPI.handleCurrent)
	mux.HandleFunc("/__solomon/model-visibility", modelAPI.handleVisibility)
	mux.HandleFunc("/__solomon/disconnect-provider", modelAPI.handleDisconnectProvider)
	mux.HandleFunc("/__solomon/connect-provider", modelAPI.handleConnectProvider)
	mux.HandleFunc("/__solomon/provider-quotas", modelAPI.handleQuotas)
	mux.HandleFunc("/__solomon/provider-quotas/reset", modelAPI.handleQuotaReset)
	mux.HandleFunc("/__solomon/terminal", terminalAPI.handleWebSocket)
	mux.Handle("/", frontend)
	httpServer.Handler = requestDiagnostics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowNetworkRequest(w, r) || !allowDeviceRequest(w, r) {
			return
		}
		if r.URL.Path == "/health" || r.URL.Path == "/__solomon" || strings.HasPrefix(r.URL.Path, "/__solomon/") {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin != "" {
				if !terminalOriginAllowed(r) {
					if r.Method == http.MethodOptions {
						writeAPIError(w, http.StatusForbidden, errors.New("request origin is not allowed"))
						return
					}
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
				}
			}
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Range")
			w.Header().Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Length, Content-Range, X-Solomon-Request-ID")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				if origin == "" {
					writeAPIError(w, http.StatusForbidden, errors.New("request origin is required"))
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		mux.ServeHTTP(w, r)
	}))

	shutdownDone := make(chan struct{})
	go func() {
		<-serviceCtx.Done()
		fmt.Fprintf(os.Stderr, "solomon server shutting down: %v\n", context.Cause(serviceCtx))
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			_ = httpServer.Close()
		}
		// Let hijacked terminal connections send their restart notice.
		terminalAPI.clients.Wait()
		close(shutdownDone)
	}()
	err = httpServer.Serve(listener)
	cancelService(err)
	<-shutdownDone
	return err
}

func startVite(directory string) (*url.URL, *exec.Cmd, error) {
	portListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	port := portListener.Addr().(*net.TCPAddr).Port
	_ = portListener.Close()
	viteURL, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(port))
	cmd := viteCommand(directory, port)
	cmd.Dir = directory
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	cmd, err = startSupervisedVite(cmd)
	if err != nil {
		return nil, nil, err
	}
	deadline := time.Now().Add(10 * time.Second)
	client := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 250 * time.Millisecond}
	for time.Now().Before(deadline) {
		response, err := client.Get(viteURL.String())
		if err == nil {
			ready := response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices
			_ = response.Body.Close()
			if ready {
				return viteURL, cmd, nil
			}
		}
		if supervisedViteExited(cmd) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	stopManagedProcess(cmd)
	return nil, nil, fmt.Errorf("Vite did not become ready; inspect with: solomon server logs")
}

// viteCommand invokes Vite through Node directly when the local dependency is
// installed. This avoids npm.cmd/cmd.exe wrapper processes on Windows, which
// can otherwise leave transient console hosts visible in Alt+Tab. The npm
// fallback keeps the test harness and older installations working while their
// dependencies are being prepared.
func viteCommand(directory string, port int) *exec.Cmd {
	var cmd *exec.Cmd
	viteEntry := filepath.Join(directory, "node_modules", "vite", "bin", "vite.js")
	if _, err := os.Stat(viteEntry); err == nil {
		if node, lookErr := exec.LookPath("node"); lookErr == nil {
			cmd = exec.Command(node, viteEntry, "--host", "127.0.0.1", "--port", strconv.Itoa(port))
		}
	}
	if cmd == nil {
		cmd = exec.Command("npm", "run", "dev", "--", "--host", "127.0.0.1", "--port", strconv.Itoa(port))
	}
	// Rolldown otherwise creates a native worker per logical CPU. Limit the
	// development server's retained allocator memory without limiting Go or builds.
	cmd.Env = os.Environ()
	if os.Getenv("RAYON_NUM_THREADS") == "" {
		cmd.Env = append(cmd.Env, "RAYON_NUM_THREADS=2")
	}
	return cmd
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		recordResponseError(w, err)
	}
}

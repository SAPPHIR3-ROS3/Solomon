package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/agentpermissions"
	guibundle "github.com/SAPPHIR3-ROS3/Solomon/v2026/gui"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/acp/bridge"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/database"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memory/meaning"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/memoryprofile"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/processidentity"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/profiling"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/clone"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/customization"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/quota"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/terminal"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/widgetframe"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/support/delivery"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/tooloutput"
	"github.com/gofrs/flock"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Options struct {
	Mode       string
	DevDir     string
	ListenAddr string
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
	lock := flock.New(database.DaemonLockPath(home))
	locked, err := lock.TryLock()
	if err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("a Solomon daemon already owns %s", home)
	}
	defer lock.Close()
	defer database.ServeAsDaemon(home)()
	if data, err := database.BorrowData(ctx, home); err != nil {
		logging.Log(logging.ERROR_LOG_LEVEL, "daemon database is unavailable", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
	} else {
		_ = data.Close()
	}
	EnableVaultSecrets(ctx)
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
	var starting *startingFrontend
	if mode == "dev" {
		viteURL, command, err := launchVite(options.DevDir)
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
		starting = &startingFrontend{ready: make(chan struct{}), next: httputil.NewSingleHostReverseProxy(viteURL)}
	}
	frontend := &developmentFrontend{state: state, process: vite}
	if starting != nil {
		frontend.handler = starting
		startCtx, cancelStart := context.WithCancel(ctx)
		frontend.cancelStart = cancelStart
		go frontend.finishStarting(startCtx, starting, vite, state.ViteURL)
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
	prepareProjectSandboxes()
	defer cancelService(nil)
	tooloutput.RetryPendingDeletions()
	go chatstore.RunChatMigration(serviceCtx)
	go database.RunArtifactCollection(serviceCtx, home)
	go delivery.Run(serviceCtx)
	frontend.ctx = serviceCtx
	terminalManager := terminal.NewManager(serviceCtx.Done())
	defer terminalManager.CloseAll()
	terminalAPI := terminal.NewAPI(terminalManager)
	httpServer := &http.Server{ConnContext: guest.ConnContext, BaseContext: func(net.Listener) context.Context { return serviceCtx }}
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
	go chatAPI.memoryQueue().Run(serviceCtx)
	go (&meaning.Index{Config: memoryQueueConfig}).Run(serviceCtx)
	defer broker.Close()
	projectAPI := newProjectAPI()
	customizationAPI := customization.New()
	modelAPI := newModelAPI()
	defer registerUpdateRoutes(mux, serviceCtx, state, func() bool {
		return chatAPI.activeRunCount() > 0 || chatAPI.clients.working.Load() > 0 || terminalManager.RunningCount() > 0
	})()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		current := frontend.snapshot()
		currentGUI := guiStatus
		if current.Mode == "dev" {
			currentGUI = "ready"
			if current.Vite != "running" {
				currentGUI = "unavailable"
			} else if frontend.isStarting() {
				currentGUI = "starting"
			}
		}
		writeJSON(w, http.StatusOK, Health{
			OK: true, Server: current, Now: time.Now().UTC(), Uptime: time.Since(state.StartedAt).Round(time.Second).String(),
			API: "ready", GUI: currentGUI, Workers: "ready", ActiveRuns: chatAPI.activeRunCount(),
		})
	})
	mux.HandleFunc("POST /_solomon/stop", func(w http.ResponseWriter, _ *http.Request) {
		const body = `{"stopping":true}`
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, body)
		_ = http.NewResponseController(w).Flush()
		cancelService(errors.New("stop requested via daemon API"))
	})
	mux.HandleFunc("GET /__solomon/notifications", handleNotifications)
	mux.HandleFunc("POST /__solomon/report", handleReport)
	mux.HandleFunc("POST /__solomon/client-diagnostics", handleClientDiagnostic)
	mux.HandleFunc("POST /__solomon/client-page-load", handleClientPageLoad)
	registerVaultAPI(mux)
	registerVaultSecretsAPI(mux)
	RegisterMemories(mux)
	mux.HandleFunc("GET /__solomon/memory", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, memoryprofile.Default.Report())
	})
	mux.HandleFunc("GET "+profiling.RoutePrefix+"{kind}", HandleProfile)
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
	mux.HandleFunc("/__solomon/filesystem-attachments", projectAPI.handleFilesystemAttachments)
	mux.HandleFunc("/__solomon/home-git-branches", projectAPI.handleHomeBranches)
	mux.HandleFunc("/__solomon/home-git-worktrees", projectAPI.handleHomeWorktrees)
	mux.HandleFunc("/__solomon/home-git-checkout", projectAPI.handleHomeCheckout)
	mux.HandleFunc("/__solomon/user-name", projectAPI.handleUserName)
	mux.HandleFunc("/__solomon/reasoning-effort", projectAPI.handleReasoningEffort)
	customizationAPI.Register(mux)
	mux.HandleFunc("/__solomon/active-agents", chatAPI.handleActiveAgents)
	mux.HandleFunc("GET /__solomon/worktree-directory", handleWorktreeDirectory)
	mux.HandleFunc("PATCH /__solomon/worktree-directory", handleWorktreeDirectory)
	mux.HandleFunc("/__solomon/network-interfaces", handleNetworkInterfaces)
	mux.HandleFunc("GET /__solomon/licenses", handleLicenses)
	mux.HandleFunc("GET "+widgetframe.Path, widgetframe.Handle)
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
	mux.HandleFunc("GET "+allowedHostsPath, handleAllowedHosts)
	mux.HandleFunc("PATCH "+allowedHostsPath, handleAllowedHosts)
	mux.HandleFunc("GET /__solomon/device-links", HandleDeviceLinks)
	mux.HandleFunc("PATCH /__solomon/device-links", HandleDeviceLinks)
	mux.HandleFunc("/__solomon/programming-languages", handleProgrammingLanguages)
	mux.HandleFunc("/__solomon/language-document", handleLanguageDocument)
	mux.HandleFunc("/__solomon/language-server", languageServerHandler(serviceCtx))
	mux.HandleFunc("POST "+languageQueryPath, handleLanguageQuery)
	mux.HandleFunc("POST /__solomon/language", handleLanguage)
	mux.HandleFunc("/__solomon/models", modelAPI.handleCatalog)
	mux.HandleFunc("/__solomon/current-model", modelAPI.handleCurrent)
	mux.HandleFunc("/__solomon/image-model", modelAPI.handleImageModel)
	mux.HandleFunc("/__solomon/video-model", modelAPI.handleVideoModel)
	mux.HandleFunc("/__solomon/model-visibility", modelAPI.handleVisibility)
	mux.HandleFunc("/__solomon/disconnect-provider", modelAPI.handleDisconnectProvider)
	mux.HandleFunc("/__solomon/connect-provider", modelAPI.handleConnectProvider)
	mux.HandleFunc("/__solomon/provider-quotas", quota.HandleQuotas)
	mux.HandleFunc("/__solomon/provider-quotas/reset", quota.HandleQuotaReset)
	mux.HandleFunc("GET "+console.Path, chatAPI.handleConsole)
	mux.HandleFunc("GET "+bridge.Path, chatAPI.handleEditor)
	mux.HandleFunc("/__solomon/terminal", terminalAPI.HandleWebSocket)
	mux.HandleFunc("/__solomon/", handleUnknownEndpoint)
	mux.Handle("/", frontend)
	httpServer.Handler = requestDiagnostics(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowNetworkRequest(w, r) || !allowDeviceRequest(w, r) || !allowRequestOrigin(w, r) {
			return
		}
		if r.URL.Path == "/health" || r.URL.Path == "/__solomon" || strings.HasPrefix(r.URL.Path, "/__solomon/") {
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin != "" {
				if !terminal.OriginAllowed(r) {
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
		terminalAPI.WaitClients()
		chatAPI.clients.wait(shutdownCtx)
		_ = runs.Default.Close(shutdownCtx)
		close(shutdownDone)
	}()
	err = httpServer.Serve(listener)
	cancelService(err)
	<-shutdownDone
	return err
}

func terminalOriginAllowed(r *http.Request) bool { return terminal.OriginAllowed(r) }
func requestHostname(hostport string) string     { return terminal.RequestHostname(hostport) }
func isLoopbackHost(host string) bool            { return terminal.IsLoopbackHost(host) }

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		recordResponseError(w, err)
	}
}

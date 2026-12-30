package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/cmd/solomonh/install"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/catalog"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	cursorint "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/integrations/cursor"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/mcp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault/keeper"
)

var (
	activeKeeper *keeper.Keeper
	secretsBase  = daemon.Base
)

func UseRemoteSecrets() {
	config.SetSecretBackend(&RelayBackend{})
	networkhttp.SecretRelay = RelaySecretRequest
	mcp.AlignThroughDaemon = AlignMCPThroughDaemon
	mcp.StdioSecrets = MCPStdioSecretsThroughDaemon
	cursorint.EnsureThroughDaemon = EnsureCursorSidecarThroughDaemon
	config.RecoverVault = func(ctx context.Context) error {
		defer forgetRelayed()
		return daemon.JSON(ctx, http.MethodPost, "/__solomon/vault/repair", nil, nil)
	}
}

func useVaultKeeper(ctx context.Context) {
	home, err := paths.SolomonHome()
	if err != nil {
		config.SetVaultProblem(err)
		return
	}
	log, err := LogPath()
	if err != nil {
		config.SetVaultProblem(err)
		return
	}
	startKeeping(&keeper.Keeper{Context: ctx, Home: home, Log: log, Launch: vault.Launcher().Launch})
}

func startKeeping(k *keeper.Keeper) {
	reloaded := k.Changed
	k.Changed = func() {
		if reloaded != nil {
			defer reloaded()
		}
		forgetRelayed()
		catalog.Invalidate()
		if _, err := config.Load(); err != nil {
			logging.Diagnostic("reload after the vault changed failed", map[string]any{"error": err.Error()})
		}
	}
	activeKeeper, secretsBase = k, k.Base
	UseRemoteSecrets()
	config.RecoverVault = recoverVault
	k.Go(func() {
		if _, err := k.Base(k.Context); err != nil {
			logging.Diagnostic("vault keeper not running", map[string]any{"reason": err.Error()})
			return
		}
		if err := daemonJSON(k.Context, http.MethodGet, "/__solomon/vault", nil, nil); err != nil {
			logging.Diagnostic("MCP secrets not aligned", map[string]any{"reason": err.Error()})
		}
	})
}

func forgetRelayed() {
	if backend, ok := config.CurrentSecretBackend().(*RelayBackend); ok {
		backend.forget()
	}
}

func recoverVault(ctx context.Context) error {
	if !paths.IsDefaultHome() {
		return errors.New("SOLOMON_HOME is not the standard folder")
	}
	if vault.ServiceReady(ctx) != nil {
		if err := install.Repair(ctx); err != nil {
			return err
		}
	}
	if activeKeeper != nil {
		activeKeeper.Retry()
		if _, err := activeKeeper.Base(ctx); err != nil {
			return err
		}
	}
	forgetRelayed()
	_, err := config.SecretEntries(ctx)
	return err
}

func handleVaultRepair(w http.ResponseWriter, r *http.Request) {
	vaultAction(w, r, func(ctx context.Context, _ vaultBody) (any, error) { return nil, recoverVault(ctx) })
}

func throughKeeper(allowed func(http.ResponseWriter, *http.Request) bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if activeKeeper == nil {
			next(w, r)
			return
		}
		if !allowed(w, r) {
			return
		}
		if r.Method == http.MethodGet {
			_, _ = config.Load()
		}
		base, err := activeKeeper.Base(r.Context())
		if err != nil {
			if r.URL.Path == "/__solomon/vault" {
				writeJSON(w, http.StatusOK, VaultStatus{Error: err.Error(), Keys: []string{}})
				return
			}
			writeAPIError(w, http.StatusServiceUnavailable, err)
			return
		}
		target, err := url.Parse(base)
		if err != nil {
			writeAPIError(w, http.StatusBadGateway, err)
			return
		}
		if r.Method != http.MethodGet {
			defer forgetRelayed()
		}
		_ = http.NewResponseController(w).EnableFullDuplex()
		(&httputil.ReverseProxy{
			Transport:     daemon.HTTP.Transport,
			FlushInterval: -1,
			Rewrite: func(request *httputil.ProxyRequest) {
				request.SetURL(target)
				request.Out.Header.Del("Origin")
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) { writeAPIError(w, http.StatusBadGateway, err) },
		}).ServeHTTP(w, r)
	}
}

func RunVaultKeeper(ctx context.Context) error {
	return keeper.Serve(ctx, func(ctx context.Context) (http.Handler, error) {
		client := vaultClient()
		if _, err := client.Status(ctx); err != nil {
			return nil, err
		}
		return keeperHandler(client), nil
	})
}

func keeperHandler(client *vault.Client) http.Handler {
	config.KeepVaultOnly(true)
	secretStore = vault.NewStore(client)
	config.SetSecretBackend(secretStore)
	mux := http.NewServeMux()
	registerVaultAPI(mux)
	registerVaultSecretsAPI(mux)
	return mux
}

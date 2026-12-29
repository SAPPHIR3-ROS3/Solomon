package app

import (
	"context"
	_ "embed"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/lifecycle"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	serverruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed assets/icon.png
var appIcon []byte

func Run() {
	if err := configureDiagnostics(); err != nil {
		log.Printf("configure desktop logging: %v", err)
	}
	if err := ensureDesktopServer(); err != nil {
		log.Printf("daemon startup: %v", err)
		logging.Diagnostic("desktop daemon startup failed", map[string]any{"error": err.Error()})
	}
	serverruntime.SetDesktopRecovery(recoverDesktopServer)
	bridge, closeProxy, err := startDesktopProxy()
	if err != nil {
		log.Fatal(err)
	}
	defer closeProxy()
	var stopSignals context.CancelFunc
	var cleanupClient func()
	stopped := make(chan struct{})
	if err := wails.Run(&options.App{
		Title:                    "Solomon",
		Width:                    1280,
		Height:                   840,
		EnableDefaultContextMenu: true,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop: true,
		},
		OnStartup: func(ctx context.Context) {
			bridge.ctx = ctx
			if !disableWebRTC() {
				logging.Diagnostic("desktop WebRTC could not be disabled", nil)
			}
			shutdown, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
			stopSignals = stop
			request, cleanup, err := lifecycle.RegisterClient(ctx, "desktop", desktopRestartArgs())
			if err != nil {
				log.Printf("register desktop: %v", err)
				wailsruntime.Quit(ctx)
				return
			}
			cleanupClient = cleanup
			go func() {
				select {
				case <-request:
				case <-shutdown.Done():
				}
				lifecycle.QuitUntilStopped(stopped, lifecycle.QuitRetry, lifecycle.QuitLimit, func() { wailsruntime.Quit(ctx) }, func() {
					logging.Diagnostic("desktop ignored quit requests; forcing exit", nil)
					cleanup()
					os.Exit(0)
				})
			}()
		},
		OnShutdown: func(context.Context) {
			close(stopped)
			if cleanupClient != nil {
				cleanupClient()
			}
			if stopSignals != nil {
				stopSignals()
			}
		},
		AssetServer: &assetserver.Options{
			Handler: serverruntime.DesktopFrontend(),
		},
		BackgroundColour: &options.RGBA{R: 6, G: 28, B: 59, A: 1},
		Bind: []interface{}{
			bridge,
		},
		Mac: &mac.Options{
			// Keep the title bar hidden while reserving the native inset area for
			// macOS traffic lights.
			TitleBar: mac.TitleBarHiddenInset(),
		},
		Linux: &linux.Options{
			Icon:        appIcon,
			ProgramName: "solomon",
		},
	}); err != nil {
		log.Fatal(err)
	}
}

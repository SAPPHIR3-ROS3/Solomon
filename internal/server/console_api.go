package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands"
	agentruntime "github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/runtime"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon/console"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/project"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/editor"
	"github.com/gorilla/websocket"
)

// localProcessRequest accepts programs of the same user on this computer, not
// pages in a browser.
func localProcessRequest(r *http.Request) bool {
	if r.Header.Get("Origin") != "" || !isLocalHostRequest(r) {
		return false
	}
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
		return vaultPeerIsCurrentUser(r) == nil
	}
	return true
}

// localClients follows the commands and editors connected to the daemon.
type localClients struct {
	open    sync.WaitGroup
	working atomic.Int64
}

func (c *localClients) accept(w http.ResponseWriter, r *http.Request, serve func(context.Context, *websocket.Conn)) {
	if !localProcessRequest(r) {
		writeAPIError(w, http.StatusForbidden, errors.New("only local Solomon processes can use this connection"))
		return
	}
	c.open.Add(1)
	defer c.open.Done()
	connection, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer connection.Close()
	serve(r.Context(), connection)
}

func (c *localClients) work() (done func()) {
	c.working.Add(1)
	return func() { c.working.Add(-1) }
}

func (c *localClients) wait(ctx context.Context) {
	closed := make(chan struct{})
	go func() {
		c.open.Wait()
		close(closed)
	}()
	select {
	case <-closed:
	case <-ctx.Done():
	}
}

func (a *chatAPI) handleConsole(w http.ResponseWriter, r *http.Request) {
	a.clients.accept(w, r, func(ctx context.Context, connection *websocket.Conn) {
		defer a.clients.work()()
		session, err := console.Accept(ctx, connection)
		if err != nil {
			return
		}
		session.Exit(a.runConsole(session))
	})
}

func (a *chatAPI) runConsole(session *console.Session) error {
	request := session.Request
	if !filepath.IsAbs(request.Directory) {
		return errors.New("the working directory must be absolute")
	}
	if info, err := os.Stat(request.Directory); err != nil || !info.IsDir() {
		return errors.New("the working directory does not exist")
	}
	root, projectID, err := project.Resolve(request.Directory)
	if err != nil {
		return err
	}
	logging.Log(logging.INFO_LOG_LEVEL, "command from a terminal", logging.LogOptions{Params: map[string]any{"command": request.Command}})
	deps := commands.Deps{Ctx: session.Context(), Out: session, Stdin: session, ProjHex: projectID, ProjRoot: root}
	switch request.Command {
	case console.CommandAdd:
		return commands.Add(deps, request.Arguments)
	case console.CommandRemove:
		return commands.Remove(deps, request.Arguments)
	case console.CommandExec:
		return a.runOneShot(session, projectID, root)
	}
	return fmt.Errorf("unknown command: %s", request.Command)
}

func (a *chatAPI) handleEditor(w http.ResponseWriter, r *http.Request) {
	a.clients.accept(w, r, func(ctx context.Context, connection *websocket.Conn) {
		host := editor.Host{
			Web:     &a.webAccess,
			Prepare: func(rt *agentruntime.Runtime) { rt.ActiveServerSettings = a.ActiveServerSettings },
			Working: a.clients.work,
		}
		if err := host.Serve(ctx, connection); err != nil && ctx.Err() == nil {
			logging.Log(logging.WARNING_LOG_LEVEL, "editor connection ended", logging.LogOptions{Params: map[string]any{"err": err.Error()}})
		}
	})
}

package terminal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/httpx"
	"github.com/gorilla/websocket"
)

type API struct {
	manager *Manager
	clients sync.WaitGroup
}

type terminalControlMessage struct {
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
	Type string `json:"type"`
}

func NewAPI(manager *Manager) *API {
	return &API{manager: manager}
}

func (a *API) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	a.clients.Add(1)
	defer a.clients.Done()
	if r.Method != http.MethodGet && r.Method != http.MethodDelete {
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	if !OriginAllowed(r) {
		writeAPIError(w, http.StatusForbidden, errors.New("terminal origin is not allowed"))
		return
	}
	query := r.URL.Query()
	if r.Method == http.MethodDelete {
		id := strings.TrimSpace(query.Get("session_id"))
		if id == "" {
			writeAPIError(w, http.StatusBadRequest, errors.New("terminal session id is required"))
			return
		}
		if err := a.manager.Close(id); err != nil && !errors.Is(err, errTerminalSessionNotFound) {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	after, err := parseUintQuery(query.Get("after"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid terminal output cursor"))
		return
	}
	cols, err := parseIntQuery(query.Get("cols"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid terminal columns"))
		return
	}
	rows, err := parseIntQuery(query.Get("rows"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid terminal rows"))
		return
	}

	upgrader := websocket.Upgrader{
		CheckOrigin:     OriginAllowed,
		ReadBufferSize:  32 << 10,
		WriteBufferSize: 32 << 10,
	}
	connection, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer connection.Close()
	connection.SetReadLimit(1 << 20)

	sessionID := strings.TrimSpace(query.Get("session_id"))
	mode := strings.TrimSpace(query.Get("mode"))
	var session *terminalSession
	if sessionID == "" {
		if mode == "tui" {
			session, err = a.manager.CreateTUI(query.Get("path"), cols, rows, query.Get("no_color") == "1")
		} else {
			session, err = a.manager.Create(query.Get("path"), cols, rows)
		}
	} else {
		session, err = a.manager.Get(sessionID)
		// A daemon restart invalidates the client's persisted session id. Start a
		// fresh daemon-owned PTY in that case so the client can recover without
		// getting stuck retrying a permanent 404.
		if errors.Is(err, errTerminalSessionNotFound) {
			if mode == "tui" {
				session, err = a.manager.CreateTUI(query.Get("path"), cols, rows, query.Get("no_color") == "1", sessionID)
			} else {
				session, err = a.manager.Create(query.Get("path"), cols, rows)
			}
			after = 0
		}
		if err == nil && session.Info().Running && cols > 0 && rows > 0 {
			err = session.Resize(cols, rows)
		}
	}
	if err != nil {
		_ = writeTerminalJSON(connection, map[string]any{
			"message": err.Error(),
			"type":    "solomon-error",
		})
		return
	}

	replay, events, done, unsubscribe := session.Subscribe(r.Context(), after)
	defer unsubscribe()
	if err := writeTerminalJSON(connection, map[string]any{
		"cwd":        session.Info().Cwd,
		"seq":        session.Info().Seq,
		"id":         session.Info().ID,
		"type":       "solomon-terminal",
		"daemon_pid": os.Getpid(),
	}); err != nil {
		return
	}
	hiddenInput := false
	sendStatus := func() error {
		status := terminalCommandStatus(session)
		hiddenInput = status["hidden_input"] == true
		return writeTerminalJSON(connection, status)
	}
	if err := sendStatus(); err != nil {
		return
	}
	for _, output := range replay {
		if err := writeTerminalOutput(connection, output); err != nil {
			return
		}
	}

	inputErrors := make(chan error, 1)
	go func() {
		for {
			messageType, data, readErr := connection.ReadMessage()
			if readErr != nil {
				inputErrors <- readErr
				return
			}
			if messageType == websocket.BinaryMessage {
				if writeErr := session.Write(data); writeErr != nil {
					inputErrors <- writeErr
					return
				}
				continue
			}
			if writeErr := a.handleInput(session, data); writeErr != nil {
				inputErrors <- writeErr
				return
			}
		}
	}()

	statusTicker := time.NewTicker(200 * time.Millisecond)
	defer statusTicker.Stop()
	for {
		select {
		case <-statusTicker.C:
			if err := sendStatus(); err != nil {
				return
			}
		case output := <-events:
			if session.HiddenInput() != hiddenInput {
				if err := sendStatus(); err != nil {
					return
				}
			}
			if err := writeTerminalOutput(connection, output); err != nil {
				return
			}
		case <-done:
			select {
			case <-a.manager.ctx:
				_ = writeTerminalJSON(connection, map[string]any{"type": "solomon-restarting"})
				return
			default:
			}
			for {
				select {
				case output := <-events:
					if err := writeTerminalOutput(connection, output); err != nil {
						return
					}
				default:
					_ = writeTerminalJSON(connection, map[string]any{"running": false, "type": "solomon-status"})
					_ = writeTerminalJSON(connection, map[string]any{"type": "solomon-exit"})
					return
				}
			}
		case <-inputErrors:
			return
		case <-a.manager.ctx:
			_ = writeTerminalJSON(connection, map[string]any{"type": "solomon-restarting"})
			return
		}
	}
}

func OriginAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// CLI/TUI WebSocket clients do not send an Origin header. Browser
		// clients are checked below, so this does not weaken the browser path.
		return true
	}
	parsed, err := url.Parse(origin)
	if err == nil && parsed.Scheme == "wails" && parsed.Host == "wails" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && (parsed.Path == "" || parsed.Path == "/") {
		return true
	}
	if err != nil || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Host, r.Host) {
		return true
	}
	// Wails serves the shared frontend from wails.localhost while its API
	// connection targets the daemon's loopback URL.
	originHost := strings.ToLower(parsed.Hostname())
	if originHost == "wails.localhost" {
		return true
	}
	requestHost := strings.ToLower(requestHostname(r.Host))
	if originHost == "localhost" && (requestHost == "localhost" || isLoopbackHost(requestHost)) {
		return true
	}
	if originIP := net.ParseIP(originHost); originIP != nil && originIP.IsLoopback() && isLoopbackHost(requestHost) {
		return true
	}
	return false
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func requestHostname(hostport string) string {
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return strings.Trim(host, "[]")
	}
	return strings.Trim(hostport, "[]")
}

func (a *API) handleInput(session *terminalSession, data []byte) error {
	var control terminalControlMessage
	if len(data) > 0 && data[0] == '{' && json.Unmarshal(data, &control) == nil {
		switch control.Type {
		case "resize":
			return session.Resize(control.Cols, control.Rows)
		case "close":
			if err := a.manager.Close(session.Info().ID); err != nil {
				return err
			}
			return errors.New("terminal session closed by client")
		}
	}
	return session.Write(data)
}

func writeTerminalJSON(connection *websocket.Conn, value any) error {
	if err := connection.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	return connection.WriteJSON(value)
}

func RequestHostname(hostport string) string { return requestHostname(hostport) }
func IsLoopbackHost(host string) bool        { return isLoopbackHost(host) }

func (a *API) WaitClients() { a.clients.Wait() }

func writeAPIError(w http.ResponseWriter, status int, err error) { httpx.WriteError(w, status, err) }

func writeTerminalOutput(connection *websocket.Conn, output terminalOutput) error {
	return writeTerminalJSON(connection, map[string]any{
		"data": base64.StdEncoding.EncodeToString(output.Data),
		"seq":  output.Seq,
		"type": "solomon-output",
	})
}

func parseIntQuery(value string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return strconv.Atoi(value)
}

func parseUintQuery(value string) (uint64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	return strconv.ParseUint(value, 10, 64)
}

func terminalCommandStatus(session *terminalSession) map[string]any {
	status := map[string]any{"running": false, "type": "solomon-status", "hidden_input": session.HiddenInput()}
	if process, ok := session.process.(interface{ Foreground() (bool, string) }); ok {
		running, title := process.Foreground()
		status["running"] = running && session.Info().Running
		status["title"] = title
	}
	return status
}

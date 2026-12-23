package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/tools"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/programming/broker"
	"github.com/gorilla/websocket"
)

const languageQueryPath = "/__solomon/language-query"

func languageServerHandler(service context.Context) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		root, err := registeredProjectRoot(r.URL.Query().Get("project"))
		if err != nil {
			writeAPIError(w, 404, err)
			return
		}
		if _, err = safeWorkspacePath(root, r.URL.Query().Get("path")); err != nil {
			writeAPIError(w, 400, err)
			return
		}
		if root, err = filepath.EvalSymlinks(root); err != nil {
			writeAPIError(w, 404, err)
			return
		}
		languages, err := config.ReadProgrammingLanguages()
		if err != nil {
			writeAPIError(w, 500, err)
			return
		}
		id := r.URL.Query().Get("language")
		language, ok := languages[id]
		if !ok {
			writeAPIError(w, 404, errors.New("language has not been registered"))
			return
		}
		server := programming.Resolve(id, language)
		if !server.Available {
			writeAPIError(w, 409, errors.New(server.Reason))
			return
		}
		upgrader := websocket.Upgrader{CheckOrigin: terminalOriginAllowed}
		connection, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		connection.SetReadLimit(programming.MaxMessageSize)
		var writing sync.Mutex
		editor, release, err := broker.Edit(service, root, id, server, language, func(message any) error {
			writing.Lock()
			defer writing.Unlock()
			_ = connection.SetWriteDeadline(time.Now().Add(15 * time.Second))
			err := connection.WriteJSON(message)
			if err != nil {
				_ = connection.Close()
			}
			return err
		})
		if err != nil {
			_ = connection.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1011, "Language server could not start"), time.Now().Add(time.Second))
			return
		}
		defer release()
		finished := make(chan struct{})
		defer close(finished)
		go func() {
			select {
			case <-service.Done():
			case <-editor.Done():
			case <-finished:
			}
			_ = connection.Close()
		}()
		for {
			kind, data, err := connection.ReadMessage()
			if err != nil || kind != websocket.TextMessage || editor.Handle(data) != nil {
				return
			}
		}
	}
}

func handleLanguageQuery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	allowed := r.Header.Get("Origin") == "" && isLocalHostRequest(r)
	switch runtime.GOOS {
	case "linux", "darwin", "windows":
		allowed = allowed && vaultPeerIsCurrentUser(r) == nil
	}
	if !allowed {
		writeAPIError(w, http.StatusForbidden, errors.New("language servers are available only to local Solomon processes"))
		return
	}
	var request broker.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&request); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, broker.Query(r.Context(), request))
}

func handleLanguage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !terminalOriginAllowed(r) {
		writeAPIError(w, http.StatusForbidden, errors.New("request origin is not allowed"))
		return
	}
	root, err := registeredProjectRoot(r.URL.Query().Get("project"))
	if err != nil {
		writeAPIError(w, http.StatusNotFound, err)
		return
	}
	var arguments json.RawMessage
	if err := decodeJSONBody(w, r, &arguments, 1<<20); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	result, err := tools.QueryLanguageServer(r.Context(), root, arguments)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func LanguageServersThroughDaemon(ensure func(context.Context) error) func(context.Context, broker.Request) (broker.Response, error) {
	return func(ctx context.Context, request broker.Request) (broker.Response, error) {
		var response broker.Response
		err := daemonJSON(ctx, http.MethodPost, languageQueryPath, request, &response)
		if errors.Is(err, errRelayRefused) {
			return response, fmt.Errorf("%w; if the Solomon daemon is older than this command, restart it", err)
		}
		if err == nil || ctx.Err() != nil {
			return response, err
		}
		if err := ensure(ctx); err != nil {
			return response, fmt.Errorf("language servers run in the Solomon daemon, which could not start: %w", err)
		}
		response = broker.Response{}
		return response, daemonJSON(ctx, http.MethodPost, languageQueryPath, request, &response)
	}
}

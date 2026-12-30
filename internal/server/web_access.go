package server

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/docs"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/paths"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

func (a *chatAPI) webAccessRequestAllowed(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" && r.Header.Get("Authorization") != "" {
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if a.webApprovalToken != "" && isLoopbackHost(remote) && isLoopbackHost(requestHostname(r.Host)) &&
			subtle.ConstantTimeCompare([]byte(token), []byte(a.webApprovalToken)) == 1 {
			return true
		}
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("invalid local web approval credentials"))
		return false
	}
	if !interfaceRequest(r) {
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("web permissions require a Solomon UI request"))
		return false
	}
	return true
}

func interfaceRequest(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return r.Method == http.MethodGet && terminalOriginAllowed(r)
	}
	parsed, err := url.Parse(origin)
	sameOrigin := err == nil && strings.EqualFold(parsed.Host, r.Host)
	return terminalOriginAllowed(r) && (sameOrigin || isDesktopOrigin(origin))
}

func (a *chatAPI) handleWebPending(w http.ResponseWriter, r *http.Request) {
	if !a.webAccessRequestAllowed(w, r) {
		return
	}
	project, chat := r.URL.Query().Get("project"), r.URL.Query().Get("chat")
	if project == "" || chat == "" {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("project and chat are required"))
		return
	}
	key := project + "\x00" + chat
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, a.webAccess.Pending(key))
		return
	}
	var decision struct {
		ID      string `json:"id"`
		Action  string `json:"action"`
		Section string `json:"section"`
	}
	if err := decodeJSONBody(w, r, &decision, 4096); err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	if err := a.webAccess.Decide(key, decision.ID, decision.Action, decision.Section); err != nil {
		writeAPIError(w, http.StatusConflict, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *chatAPI) handleWebGrants(w http.ResponseWriter, r *http.Request) {
	if !a.webAccessRequestAllowed(w, r) {
		return
	}
	if r.Method == http.MethodDelete {
		var grant webaccess.Grant
		if err := decodeJSONBody(w, r, &grant, 64<<10); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if err := a.webAccess.Revoke(grant); err != nil {
			writeAPIError(w, http.StatusInternalServerError, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	grants, err := a.webAccess.Grants()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	domains := make(map[string]bool)
	urls := make([]string, len(grants))
	for i, grant := range grants {
		urls[i] = grant.Label()
		if parsed, err := url.Parse(grant.URL); err == nil && parsed.Hostname() != "" {
			domains[parsed.Hostname()] = true
		}
	}
	query := r.URL.Query().Get("q")
	matches := make([]webaccess.Grant, 0, 5)
	if query != "" {
		for _, index := range docs.BestTextMatches(urls, query, 5) {
			matches = append(matches, grants[index])
		}
	} else {
		for i := len(grants) - 1; i >= 0 && len(matches) < 5; i-- {
			matches = append(matches, grants[i])
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"domains": len(domains), "matches": matches})
}

func (a *chatAPI) registerWebAccess(mux *http.ServeMux) (func(), error) {
	path, err := paths.WebApprovalClientPath()
	if err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".web-approval-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(file.Name())
	token := rand.Text()
	_, err = file.WriteString(token)
	closeErr := file.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return nil, err
	}
	a.webApprovalToken = token
	mux.HandleFunc("GET /__solomon/agent-permissions/backends", handleIsolationBackends)
	mux.HandleFunc("GET /__solomon/web-access/pending", a.handleWebPending)
	mux.HandleFunc("POST /__solomon/web-access/pending", a.handleWebPending)
	mux.HandleFunc("GET /__solomon/secret-requests", a.handleSecretRequests)
	mux.HandleFunc("POST /__solomon/secret-requests", a.handleSecretRequests)
	mux.HandleFunc("GET /__solomon/web-access/grants", a.handleWebGrants)
	mux.HandleFunc("DELETE /__solomon/web-access/grants", a.handleWebGrants)
	return func() { _ = os.Remove(path) }, nil
}

package server

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/profiling"
)

func HandleProfile(w http.ResponseWriter, r *http.Request) {
	site := r.Header.Get("Sec-Fetch-Site")
	if !isLocalHostRequest(r) || (site != "" && site != "none" && site != "same-origin") {
		w.Header().Set("Cache-Control", "no-store")
		writeAPIError(w, http.StatusForbidden, errors.New("profiles are available only from the local host"))
		return
	}
	profiling.Serve(w, r)
}

func isLocalHostRequest(r *http.Request) bool {
	remote, _, _ := net.SplitHostPort(r.RemoteAddr)
	host := requestHostname(r.Host)
	return isLoopbackHost(remote) && (strings.EqualFold(host, "localhost") || isLoopbackHost(host)) && terminalOriginAllowed(r)
}

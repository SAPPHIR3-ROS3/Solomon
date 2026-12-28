package server

import (
	"errors"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

const allowedHostsPath = "/__solomon/allowed-hosts"

func allowRequestOrigin(w http.ResponseWriter, r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if terminalOriginAllowed(r) {
		return true
	}
	writeAPIError(w, http.StatusForbidden, errors.New("request origin is not allowed"))
	return false
}

func handleAllowedHosts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPatch {
		var request struct {
			Host    string `json:"host"`
			Allowed *bool  `json:"allowed"`
		}
		if err := decodeJSONBody(w, r, &request, 4096); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if request.Allowed == nil {
			writeAPIError(w, http.StatusBadRequest, errors.New("allowed is required"))
			return
		}
		if err := networkpolicy.SetHostname(request.Host, *request.Allowed); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
	}
	policy, err := networkpolicy.Read()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	hosts := policy.AllowedHosts
	if hosts == nil {
		hosts = []string{}
	}
	writeJSON(w, http.StatusOK, hosts)
}

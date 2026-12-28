package server

import (
	"errors"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
	"net"
	"net/http"
)

func HandleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
	handleNetworkInterfaces(w, r)
}

func handleNetworkInterfaces(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
	case http.MethodPatch:
		var request struct {
			Outbound *string `json:"outbound_interface"`
			Name     string  `json:"name"`
			Enabled  *bool   `json:"enabled"`
		}
		if err := decodeJSONBody(w, r, &request, 4096); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		if request.Outbound != nil {
			if request.Enabled != nil || request.Name != "" {
				writeAPIError(w, http.StatusBadRequest, errors.New("cannot combine inbound and outbound changes"))
				return
			}
			if err := networkpolicy.SetOutbound(*request.Outbound); err != nil {
				writeAPIError(w, http.StatusBadRequest, err)
				return
			}
		} else {
			if request.Enabled == nil {
				writeAPIError(w, http.StatusBadRequest, errors.New("enabled is required"))
				return
			}
			if err := networkpolicy.Set(request.Name, *request.Enabled); err != nil {
				writeAPIError(w, http.StatusBadRequest, err)
				return
			}
		}
	default:
		w.Header().Set("Allow", "GET, PATCH")
		writeAPIError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	rows, err := networkpolicy.List()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	p, err := networkpolicy.Read()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err)
		return
	}
	selected := p.OutboundInterface
	if selected == "" {
		selected = "auto"
	}
	w.Header().Set("X-Solomon-Outbound-Interface", selected)
	writeJSON(w, http.StatusOK, rows)
}

func AllowNetworkRequest(w http.ResponseWriter, r *http.Request) bool {
	return allowNetworkRequest(w, r)
}

func allowNetworkRequest(w http.ResponseWriter, r *http.Request) bool {
	if err := guest.Check(r); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return false
	}
	if local, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && !networkpolicy.AllowedLocal(local.IP) {
		http.Error(w, "Solomon access is disabled on this network interface", http.StatusForbidden)
		return false
	}
	p, err := networkpolicy.Read()
	if err != nil || !p.AllowedHostname(r.Host) {
		http.Error(w, "Solomon access via this MagicDNS name is disabled", http.StatusForbidden)
		return false
	}
	if !p.KnownHostname(r.Host) {
		name := requestHostname(r.Host)
		http.Error(w, fmt.Sprintf("Solomon does not know the host name %q. To allow it, run on this computer: solomon access host %s on", name, name), http.StatusForbidden)
		return false
	}
	return true
}

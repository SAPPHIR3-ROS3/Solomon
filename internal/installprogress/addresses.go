package installprogress

import (
	"net/netip"
	"net/url"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
)

func AddressFacts(state daemon.State, policy networkpolicy.Policy) []Fact {
	facts := []Fact{{Name: "Local", Value: state.LocalURL}}
	for _, kind := range []string{"local", "tailscale"} {
		for _, address := range state.Addresses {
			if (address.Kind == "tailscale") != (kind == "tailscale") || address.URL == state.LocalURL || policy.Disabled[address.Interface] {
				continue
			}
			fact := Fact{Name: "Network", Value: address.URL, Note: address.Interface}
			if kind == "tailscale" {
				fact.Name = "Tailscale"
				if host := hostName(address.URL); host != "" {
					if !policy.AllowedHostname(host) {
						continue
					}
					fact.Note = "MagicDNS"
				}
			}
			facts = append(facts, fact)
		}
	}
	return facts
}

func hostName(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	if _, err := netip.ParseAddr(parsed.Hostname()); err == nil {
		return ""
	}
	return parsed.Hostname()
}

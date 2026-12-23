package networkhttp

import (
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// SecretRelay, when set, sends a request that carries vault placeholders
// through the daemon, which puts the real secrets in. Processes other than
// the daemon solomonh launched set it; see vault.Placeholder.
var SecretRelay func(*http.Request) (*http.Response, error)

// CarriesSecretPlaceholder reports whether the URL or a header of req holds a
// vault placeholder.
func CarriesSecretPlaceholder(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if strings.Contains(req.URL.String(), vault.PlaceholderMarker) {
		return true
	}
	for _, values := range req.Header {
		for _, value := range values {
			if strings.Contains(value, vault.PlaceholderMarker) {
				return true
			}
		}
	}
	return false
}

func relaySecret(req *http.Request) (*http.Response, bool, error) {
	relay := SecretRelay
	if relay == nil || !CarriesSecretPlaceholder(req) {
		return nil, false, nil
	}
	response, err := relay(req)
	return response, true, err
}

package anthropic

import (
	"net/http"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/anthropic/claude"
)

const APIVersion = claude.APIVersion

type Auth struct {
	Token string
}

func AuthFromAPIKey(token string) Auth {
	return Auth{Token: strings.TrimSpace(token)}
}

// ApplyTo remains available to callers constructing auxiliary requests. SDK
// requests retain the SDK's real Go runtime/version metadata.
func (a Auth) ApplyTo(req *http.Request) {
	req.Header.Set("anthropic-version", APIVersion)
	req.Header.Del("Authorization")
	req.Header.Set("x-api-key", a.Token)
}

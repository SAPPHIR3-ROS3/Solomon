package claude

import (
	"fmt"
	"net/url"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/oauthutil"
)

type PKCE = oauthutil.PKCE

func NewPKCE() (PKCE, error) { return oauthutil.NewPKCE() }

func BuildAuthorizeURL(pkce PKCE) string { return buildAuthorizeURL(pkce, RedirectURI) }

func buildAuthorizeURL(pkce PKCE, redirect string) string {
	params := url.Values{}
	params.Set("code", "true")
	params.Set("client_id", ClientID)
	params.Set("response_type", "code")
	params.Set("redirect_uri", redirect)
	params.Set("scope", Scopes)
	params.Set("code_challenge", pkce.Challenge)
	params.Set("code_challenge_method", "S256")
	params.Set("state", pkce.State)
	return fmt.Sprintf("%s?%s", AuthorizeURL, params.Encode())
}

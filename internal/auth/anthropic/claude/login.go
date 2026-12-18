package claude

import (
	"context"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/oauthutil"
)

// Login keeps the browser -> authorization -> localhost redirect experience.
func Login(ctx context.Context, out io.Writer) (TokenSet, error) {
	return LoginWithBrowser(ctx, out, oauthutil.OpenBrowser)
}

// LoginWithBrowser allows desktop hosts to supply their own browser launcher.
func LoginWithBrowser(ctx context.Context, out io.Writer, browser func(string) error) (TokenSet, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if browser == nil {
		browser = oauthutil.OpenBrowser
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	return oauthutil.Loopback[TokenSet]{
		Label: "Claude",
		Path:  CallbackPath,
		Listen: func() (net.Listener, error) {
			ln, err := net.Listen("tcp", CallbackAddr)
			if err != nil {
				ln, err = net.Listen("tcp", net.JoinHostPort(CallbackHost, "0"))
			}
			return ln, err
		},
		Redirect: func(port int) string { return fmt.Sprintf("http://localhost:%d%s", port, CallbackPath) },
		AuthURL:  buildAuthorizeURL,
		Exchange: func(ctx context.Context, code string, pkce PKCE, redirect string) (TokenSet, error) {
			return exchangeCode(ctx, code, pkce.State, pkce.Verifier, redirect)
		},
	}.Run(ctx, out, browser)
}

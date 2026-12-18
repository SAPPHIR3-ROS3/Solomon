package codex

import (
	"context"
	"io"
	"net"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/auth/oauthutil"
)

// The fixed OpenAI callback port belongs to one attempt at a time. A retry
// cancels only the previous login started by this process, then waits for its
// listener to close; it never touches a listener owned by another application.
var loginMu sync.Mutex
var activeLoginCancel context.CancelFunc
var activeLoginDone chan struct{}

func claimLogin(ctx context.Context, cancel context.CancelFunc) (func(), error) {
	loginMu.Lock()
	defer loginMu.Unlock()
	if activeLoginCancel != nil {
		activeLoginCancel()
		select {
		case <-activeLoginDone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	done := make(chan struct{})
	activeLoginCancel, activeLoginDone = cancel, done
	return func() {
		close(done)
		loginMu.Lock()
		if activeLoginDone == done {
			activeLoginCancel, activeLoginDone = nil, nil
		}
		loginMu.Unlock()
	}, nil
}

// LoginWithBrowser allows desktop hosts to supply their own browser launcher.
func LoginWithBrowser(ctx context.Context, out io.Writer, browser func(string) error) (TokenSet, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if browser == nil {
		browser = openBrowser
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return TokenSet{}, err
	}
	release, err := claimLogin(ctx, cancel)
	if err != nil {
		return TokenSet{}, err
	}
	defer release()
	return oauthutil.Loopback[TokenSet]{
		Label:    "ChatGPT",
		Path:     CallbackPath,
		Listen:   func() (net.Listener, error) { return net.Listen("tcp", CallbackAddr) },
		Redirect: func(int) string { return RedirectURI },
		AuthURL:  buildAuthorizeURL,
		Exchange: func(ctx context.Context, code string, pkce PKCE, _ string) (TokenSet, error) {
			return exchangeAuthorizationCode(ctx, code, pkce.Verifier)
		},
	}.Run(ctx, out, browser)
}

package oauthutil

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"
)

// Loopback describes one browser sign-in that returns to a localhost callback.
type Loopback[T any] struct {
	Label    string
	Path     string
	Listen   func() (net.Listener, error)
	Redirect func(port int) string
	AuthURL  func(pkce PKCE, redirect string) string
	Exchange func(ctx context.Context, code string, pkce PKCE, redirect string) (T, error)
}

type loopbackResult[T any] struct {
	value T
	err   error
}

// Run owns its listener and state; canceling one attempt cannot affect another.
func (l Loopback[T]) Run(ctx context.Context, out io.Writer, browser func(string) error) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	pkce, err := NewPKCE()
	if err != nil {
		return zero, err
	}
	ln, err := l.Listen()
	if err != nil {
		return zero, fmt.Errorf("%s sign-in: cannot listen for browser redirect: %w", l.Label, err)
	}
	redirect := l.Redirect(ln.Addr().(*net.TCPAddr).Port)
	results := make(chan loopbackResult[T], 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: l.callback(ctx, pkce, redirect, results)}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case results <- loopbackResult[T]{err: err}:
			default:
			}
		}
	}()
	defer func() {
		_ = ln.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if srv.Shutdown(shutdownCtx) != nil {
			_ = srv.Close()
		}
	}()
	authURL := l.AuthURL(pkce, redirect)
	if out != nil {
		fmt.Fprintf(out, "Opening browser for %s sign-in…\n", l.Label)
		fmt.Fprintln(out, "Complete sign-in in the browser; you will return to Solomon automatically.")
		fmt.Fprintf(out, "If the browser does not open, paste this URL into a new tab:\n%s\n", authURL)
	}
	if err := browser(authURL); err != nil && out != nil {
		fmt.Fprintln(out, "Could not open the browser automatically. Use the sign-in URL above.")
	}
	select {
	case <-ctx.Done():
	case result := <-results:
		if ctx.Err() == nil {
			if result.err == nil && out != nil {
				fmt.Fprintf(out, "%s sign-in complete.\n", l.Label)
			}
			return result.value, result.err
		}
	}
	return zero, fmt.Errorf("%s sign-in: %w", l.Label, ctx.Err())
}

func (l Loopback[T]) callback(ctx context.Context, pkce PKCE, redirect string, results chan<- loopbackResult[T]) http.Handler {
	var once sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != l.Path {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		q := r.URL.Query()
		// Validate state before processing errors too: unrelated tabs cannot cancel a login.
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(pkce.State)) != 1 {
			WriteOAuthHTML(w, http.StatusBadRequest, "Sign-in link expired", "Return to the browser tab opened by this sign-in attempt.", false)
			return
		}
		if q.Get("code") == "" && q.Get("error") == "" {
			WriteOAuthHTML(w, http.StatusBadRequest, "Login failed", "Missing authorization code. Start sign-in again in Solomon.", false)
			return
		}
		first := false
		once.Do(func() { first = true })
		if !first {
			WriteOAuthHTML(w, http.StatusConflict, "Sign-in already received", "Return to Solomon to see the result.", false)
			return
		}
		var result loopbackResult[T]
		if q.Get("error") != "" {
			// Provider error codes are safe to show; do not echo arbitrary browser input.
			result.err = fmt.Errorf("%s sign-in was denied or canceled; run /connect to try again", l.Label)
		} else {
			result.value, result.err = l.Exchange(ctx, q.Get("code"), pkce, redirect)
		}
		if result.err != nil {
			WriteOAuthHTML(w, http.StatusBadRequest, "Login failed", "Authorization could not be completed. Return to Solomon and start sign-in again.", false)
		} else {
			WriteOAuthHTML(w, http.StatusOK, "Login successful", "You can close this tab and return to Solomon.", true)
		}
		_ = http.NewResponseController(w).Flush()
		select {
		case results <- result:
		case <-ctx.Done():
		}
	})
}

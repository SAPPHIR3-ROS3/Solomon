package server

import (
	"context"
	"fmt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/prompt"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/server/guest"
)

// DesktopProxy connects the native WebView to the shared daemon. It adapts the
// native origin to the desktop HTTP origin understood by older running daemons,
// so installing a new GUI does not require interrupting their active sessions.
// The caller must serve this handler exclusively on a loopback listener.
func DesktopProxy() http.Handler {
	return desktopProxy(false)
}

// DesktopFrontend makes the daemon the source of the native client's UI assets.
// Reloading a client after an update loads the daemon's matching frontend.
func DesktopFrontend() http.Handler { return desktopProxy(true) }

func isDesktopOrigin(origin string) bool {
	switch strings.TrimSpace(origin) {
	case "wails://wails", "http://wails.localhost", "https://wails.localhost":
		return true
	}
	return false
}

func clientSurface(r *http.Request, requested string) string {
	if s := strings.TrimSpace(requested); s != "" {
		return prompt.NormalizeSurface(s)
	}
	if r != nil && isDesktopOrigin(r.Header.Get("Origin")) {
		return prompt.SurfaceDesktop
	}
	return prompt.SurfaceWeb
}

func desktopProxy(frontend bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := guest.Check(r); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		isAPI := strings.HasPrefix(r.URL.Path, "/__solomon/") || r.URL.Path == "/health"
		if !isAPI && (!frontend || r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/_solomon")) {
			http.NotFound(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" && !isDesktopOrigin(origin) {
			http.Error(w, "request origin is not allowed", http.StatusForbidden)
			return
		}
		if frontend && !isAPI {
			serveDesktopFrontend(w, r, origin)
			return
		}
		serveDesktopAPI(w, r, origin, replayableRequest(r))
	})
}

func serveDesktopFrontend(w http.ResponseWriter, r *http.Request, origin string) {
	target, err := desktopDaemonTarget()
	if err != nil {
		go recoverDesktopDaemon(context.Background())
		productionFrontend().ServeHTTP(w, r)
		return
	}
	proxy := desktopReverseProxy(target, origin)
	proxy.ErrorHandler = func(w http.ResponseWriter, request *http.Request, err error) {
		logging.Diagnostic("desktop frontend fallback", map[string]any{"error_type": fmt.Sprintf("%T", err), "error": err.Error()})
		go recoverDesktopDaemon(context.Background())
		productionFrontend().ServeHTTP(w, request)
	}
	proxy.ServeHTTP(w, desktopUpstreamRequest(r, target, origin))
}

func serveDesktopAPI(w http.ResponseWriter, r *http.Request, origin string, retry bool) {
	target, err := desktopDaemonTarget()
	if err != nil {
		message := "Solomon daemon is unavailable: " + err.Error()
		if retry && r.Context().Err() == nil {
			recoverErr := recoverDesktopDaemon(r.Context())
			if recoverErr == nil {
				serveDesktopAPI(w, r, origin, false)
				return
			}
			message += "; automatic restart failed: " + recoverErr.Error()
		}
		if !retry {
			go recoverDesktopDaemon(context.Background())
		}
		logging.Diagnostic("desktop API proxy failed", map[string]any{"method": r.Method, "stage": "daemon_state", "error": message, "retry": retry})
		writeDesktopProxyError(w, origin, http.StatusServiceUnavailable, message)
		return
	}
	proxy := desktopReverseProxy(target, origin)
	proxy.ErrorHandler = func(w http.ResponseWriter, request *http.Request, err error) {
		canceled := request.Context().Err() != nil
		message := "Solomon daemon is unavailable at " + target.Host + ": " + err.Error()
		if !canceled && retry {
			recoverErr := recoverDesktopDaemon(r.Context())
			if recoverErr == nil {
				logging.Diagnostic("desktop API proxy recovered", map[string]any{"method": request.Method, "error": err.Error()})
				serveDesktopAPI(w, r, origin, false)
				return
			}
			message += "; automatic restart failed: " + recoverErr.Error()
		}
		if !canceled && !retry {
			go recoverDesktopDaemon(context.Background())
		}
		params := map[string]any{"method": request.Method, "stage": "forward", "error_type": fmt.Sprintf("%T", err), "error": message, "canceled": canceled, "retry": retry}
		if canceled {
			params["outcome"] = "canceled"
		}
		logging.Diagnostic("desktop API proxy failed", params)
		writeDesktopProxyError(w, origin, http.StatusBadGateway, message)
	}
	proxy.ServeHTTP(w, desktopUpstreamRequest(r, target, origin))
}

func desktopDaemonTarget() (*url.URL, error) {
	state, err := LoadState()
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(state.URL)
	if err != nil || target.Host == "" {
		return nil, fmt.Errorf("invalid Solomon daemon URL")
	}
	return target, nil
}

func desktopReverseProxy(target *url.URL, origin string) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(response *http.Response) error {
		if origin != "" {
			response.Header.Set("Access-Control-Allow-Origin", origin)
			response.Header.Set("Vary", "Origin")
		}
		return nil
	}
	return proxy
}

func desktopUpstreamRequest(r *http.Request, target *url.URL, origin string) *http.Request {
	request := r.Clone(r.Context())
	request.Host = target.Host
	if origin != "" {
		request.Header.Set("Origin", "http://wails.localhost")
	}
	return request
}

func replayableRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return r.Body == nil || r.Body == http.NoBody || r.ContentLength == 0
	}
	return false
}

func writeDesktopProxyError(w http.ResponseWriter, origin string, status int, message string) {
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}
	writeJSON(w, status, map[string]string{"error": message})
}

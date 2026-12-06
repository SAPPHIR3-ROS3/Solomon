package webbridge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkpolicy"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
	"github.com/gorilla/websocket"
)

const socketFrameLimit = 1 << 20

func bridgeWebSocket(lifetime, policy context.Context, w http.ResponseWriter, r *http.Request) {
	if !websocket.IsWebSocketUpgrade(r) {
		http.Error(w, "WebSocket upgrade required", http.StatusBadRequest)
		return
	}
	if policy == nil || !webaccess.Managed(policy) || policy.Err() != nil {
		http.Error(w, "no active Web permission policy", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(policy, 2*time.Minute)
	stop := context.AfterFunc(r.Context(), cancel)
	defer stop()
	defer cancel()
	upstream, err := dialWebSocket(ctx, r.URL.Query().Get("url"), websocket.Subprotocols(r), r.Header.Get("Origin"), r.Header.Get("Cookie"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	defer upstream.Close()
	protocol := upstream.Subprotocol()
	if len(websocket.Subprotocols(r)) > 0 && protocol == "" {
		http.Error(w, "upstream did not select a WebSocket subprotocol", http.StatusBadGateway)
		return
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	if protocol != "" {
		upgrader.Subprotocols = []string{protocol}
	}
	client, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer client.Close()
	stopRelay := context.AfterFunc(lifetime, func() {
		_ = client.Close()
		_ = upstream.Close()
	})
	defer stopRelay()
	upstream.SetReadLimit(socketFrameLimit)
	client.SetReadLimit(socketFrameLimit)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer upstream.Close()
		forwardSocket(client, upstream)
	}()
	forwardSocket(upstream, client)
	_ = client.Close()
	<-done
}

func dialWebSocket(ctx context.Context, raw string, protocols []string, origin, cookie string) (*websocket.Conn, error) {
	cfg, err := config.LoadOptional()
	if err != nil {
		return nil, err
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "ws" && target.Scheme != "wss" {
		return nil, fmt.Errorf("a ws or wss URL is required")
	}
	dialer := websocket.Dialer{
		NetDialContext:   networkpolicy.DialContext,
		Proxy:            http.ProxyFromEnvironment,
		HandshakeTimeout: 30 * time.Second,
		Subprotocols:     protocols,
	}
	var redirects []webaccess.Redirect
	for {
		if blocked, rule := webaccess.DomainBlocked(target.Hostname(), config.EffectiveWebFetchBlockedDomains(cfg)); blocked {
			return nil, fmt.Errorf("domain blocked (%s): %s", rule, target.Host)
		}
		if err := webaccess.Check(ctx, webaccess.Request{URL: target.String(), Method: http.MethodGet, Redirects: redirects}); err != nil {
			return nil, err
		}
		headers := make(http.Header)
		if origin != "" {
			headers.Set("Origin", origin)
		}
		if len(redirects) == 0 && cookie != "" {
			headers.Set("Cookie", cookie)
		}
		conn, response, err := dialer.DialContext(ctx, target.String(), headers)
		if err == nil {
			return conn, nil
		}
		if response == nil {
			return nil, err
		}
		_ = response.Body.Close()
		if response.StatusCode != 301 && response.StatusCode != 302 && response.StatusCode != 303 && response.StatusCode != 307 && response.StatusCode != 308 {
			return nil, err
		}
		if len(redirects) >= config.EffectiveWebFetchMaxRedirects(cfg) {
			return nil, fmt.Errorf("WebSocket redirect limit reached")
		}
		location, err := response.Location()
		if err != nil {
			return nil, err
		}
		switch location.Scheme {
		case "http":
			location.Scheme = "ws"
		case "https":
			location.Scheme = "wss"
		case "ws", "wss":
		default:
			return nil, fmt.Errorf("unsupported WebSocket redirect scheme")
		}
		if target.Scheme == "wss" && location.Scheme == "ws" {
			return nil, fmt.Errorf("WebSocket redirect would downgrade TLS")
		}
		redirects = append(redirects, webaccess.Redirect{From: target.String(), To: location.String(), Status: response.StatusCode})
		target = location
	}
}

func forwardSocket(from, to *websocket.Conn) {
	for {
		kind, data, err := from.ReadMessage()
		if err != nil {
			var closeErr *websocket.CloseError
			if errors.As(err, &closeErr) && closeErr.Code != websocket.CloseAbnormalClosure && closeErr.Code != websocket.CloseTLSHandshake {
				_ = to.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(closeErr.Code, closeErr.Text), time.Now().Add(time.Second))
			}
			return
		}
		_ = to.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if to.WriteMessage(kind, data) != nil {
			return
		}
	}
}

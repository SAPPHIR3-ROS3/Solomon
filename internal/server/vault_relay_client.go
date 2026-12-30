package server

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/daemon"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// RelayBackend is the config.SecretBackend of Solomon processes other than the
// daemon: placeholders for the secrets the daemon holds, changes sent to it.
type RelayBackend struct {
	mu      sync.Mutex
	entries map[string]string
	changed int
	until   time.Time
	failed  error
}

// forget makes the next Entries ask the daemon again.
func (b *RelayBackend) forget() {
	b.mu.Lock()
	b.until = time.Time{}
	b.changed++
	b.mu.Unlock()
}

// ForgetDaemonState makes the next use of the secrets look for the daemon again.
func ForgetDaemonState() {
	daemon.Forget()
	if backend, ok := config.CurrentSecretBackend().(*RelayBackend); ok {
		backend.forget()
	}
}

func (b *RelayBackend) Entries(ctx context.Context) (map[string]string, error) {
	b.mu.Lock()
	if time.Now().Before(b.until) {
		defer b.mu.Unlock()
		if b.failed != nil {
			return nil, b.failed
		}
		return maps.Clone(b.entries), nil
	}
	changed := b.changed
	b.mu.Unlock()
	// No lock across the request: reaching the daemon may load settings.
	var list SecretList
	err := daemonJSON(ctx, http.MethodGet, "/__solomon/vault/secrets", nil, &list)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		if changed == b.changed {
			b.failed, b.entries, b.until = err, nil, time.Now().Add(30*time.Second)
		}
		return nil, err
	}
	entries := make(map[string]string, len(list.Keys))
	for key, hint := range list.Keys {
		entries[key] = vault.Placeholder(key, hint)
	}
	for key, address := range list.Addresses {
		entries[config.SecretAddressKey(key)] = address
	}
	if changed == b.changed {
		b.failed, b.entries, b.until = nil, entries, time.Now().Add(5*time.Second)
	}
	return maps.Clone(entries), nil
}

func (b *RelayBackend) Apply(ctx context.Context, changes map[string]string) error {
	b.forget()
	defer b.forget()
	return daemonJSON(ctx, http.MethodPost, "/__solomon/vault/secrets", SecretChanges{Changes: changes}, nil)
}

// EnsureCursorSidecarThroughDaemon has the daemon run the Cursor API sidecar,
// which needs the real key.
func EnsureCursorSidecarThroughDaemon(ctx context.Context, cwd string, internalTools bool) (string, error) {
	var result struct {
		BaseURL string `json:"baseURL"`
	}
	err := daemonJSON(ctx, http.MethodPost, "/__solomon/vault/cursor-sidecar", CursorSidecarRequest{CWD: cwd, InternalTools: internalTools}, &result)
	return result.BaseURL, err
}

func daemonJSON(ctx context.Context, method, path string, body, out any) error {
	base, err := secretsBase(ctx)
	if err != nil {
		return err
	}
	return relayError(daemon.JSONAt(ctx, base, method, path, body, out))
}

// RelaySecretRequest sends req, which carries vault placeholders, through the
// daemon. Install it as networkhttp.SecretRelay outside the daemon.
func RelaySecretRequest(req *http.Request) (*http.Response, error) {
	base, err := secretsBase(req.Context())
	if err != nil {
		closeBody(req)
		return nil, fmt.Errorf("this request needs a secret from the vault: %w", err)
	}
	body := req.Body
	if body == nil {
		body = http.NoBody
	}
	relay, err := http.NewRequestWithContext(req.Context(), http.MethodPost, base+"/__solomon/vault/relay", body)
	if err != nil {
		closeBody(req)
		return nil, err
	}
	relay.ContentLength = req.ContentLength
	if req.Body == nil || req.Body == http.NoBody {
		relay.ContentLength = 0
	}
	relay.Header.Set(relayMethodHeader, req.Method)
	relay.Header.Set(relayURLHeader, req.URL.String())
	relay.Header.Set(relayHeadersHeader, encodeHeader(req.Header))
	response, err := daemon.HTTP.Do(relay)
	if err != nil {
		daemon.Forget()
		return nil, err
	}
	if response.Header.Get(relayResponseHeader) != "ok" {
		defer response.Body.Close()
		return nil, relayError(daemon.RefusalFrom(response))
	}
	status, err := strconv.Atoi(response.Header.Get(relayStatusHeader))
	if err != nil {
		response.Body.Close()
		return nil, fmt.Errorf("invalid relay response")
	}
	upstreamHeader, err := decodeHeader(response.Header.Get(relayHeadersHeader))
	if err != nil {
		response.Body.Close()
		return nil, fmt.Errorf("invalid relay response headers")
	}
	return &http.Response{
		Status:        strconv.Itoa(status) + " " + http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        upstreamHeader,
		Body:          response.Body,
		ContentLength: -1,
		Request:       req,
	}, nil
}

func closeBody(req *http.Request) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
}

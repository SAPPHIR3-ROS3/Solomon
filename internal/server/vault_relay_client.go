package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// RelayBackend is the config.SecretBackend of Solomon processes other than the
// daemon: placeholders for the secrets the daemon holds, changes sent to it.
type RelayBackend struct {
	mu      sync.Mutex
	entries map[string]string
	until   time.Time
	failed  error
}

// forget makes the next Entries ask the daemon again.
func (b *RelayBackend) forget() {
	b.mu.Lock()
	b.until = time.Time{}
	b.mu.Unlock()
}

// relayClient talks to the local daemon directly: never through a proxy and
// never through networkhttp, which would relay the relay.
var relayClient = &http.Client{Transport: &http.Transport{Proxy: nil, DisableCompression: true}}

var daemonURL struct {
	sync.Mutex
	url   string
	until time.Time
}

func localDaemonBase(ctx context.Context) (string, error) {
	daemonURL.Lock()
	defer daemonURL.Unlock()
	if time.Now().Before(daemonURL.until) {
		if daemonURL.url == "" {
			return "", config.ErrDaemonOff
		}
		return daemonURL.url, nil
	}
	state, err := LoadRunningState(ctx)
	daemonURL.until = time.Now().Add(30 * time.Second)
	daemonURL.url = ""
	if err != nil || !localDaemonURL(state.URL) {
		return "", config.ErrDaemonOff
	}
	daemonURL.url = strings.TrimRight(state.URL, "/")
	return daemonURL.url, nil
}

// ForgetDaemonState makes the next use of the secrets look for the daemon again.
func ForgetDaemonState() {
	forgetDaemon()
	if backend, ok := config.CurrentSecretBackend().(*RelayBackend); ok {
		backend.forget()
	}
}

func forgetDaemon() {
	daemonURL.Lock()
	daemonURL.until = time.Time{}
	daemonURL.Unlock()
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
	b.mu.Unlock()
	// No lock across the request: reaching the daemon may load settings.
	var list SecretList
	err := daemonJSON(ctx, http.MethodGet, "/__solomon/vault/secrets", nil, &list)
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.failed, b.entries, b.until = err, nil, time.Now().Add(30*time.Second)
		return nil, err
	}
	entries := make(map[string]string, len(list.Keys))
	for key, hint := range list.Keys {
		entries[key] = vault.Placeholder(key, hint)
	}
	for key, address := range list.Addresses {
		entries[config.SecretAddressKey(key)] = address
	}
	b.failed, b.entries, b.until = nil, entries, time.Now().Add(5*time.Second)
	return maps.Clone(entries), nil
}

func (b *RelayBackend) Apply(ctx context.Context, changes map[string]string) error {
	b.forget()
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
	base, err := localDaemonBase(ctx)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := relayClient.Do(request)
	if err != nil {
		forgetDaemon()
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return relayErrorFrom(response)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(out)
}

// RelaySecretRequest sends req, which carries vault placeholders, through the
// daemon. Install it as networkhttp.SecretRelay outside the daemon.
func RelaySecretRequest(req *http.Request) (*http.Response, error) {
	base, err := localDaemonBase(req.Context())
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
	response, err := relayClient.Do(relay)
	if err != nil {
		forgetDaemon()
		return nil, err
	}
	if response.Header.Get(relayResponseHeader) != "ok" {
		defer response.Body.Close()
		return nil, relayErrorFrom(response)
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

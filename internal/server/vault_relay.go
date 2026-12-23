package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/vault"
)

// Relay request and response headers. The original request headers travel
// encoded so the daemon's own HTTP handling never touches them.
const (
	relayMethodHeader   = "X-Solomon-Relay-Method"
	relayURLHeader      = "X-Solomon-Relay-URL"
	relayHeadersHeader  = "X-Solomon-Relay-Headers"
	relayStatusHeader   = "X-Solomon-Relay-Status"
	relayResponseHeader = "X-Solomon-Relay"
)

var relayUpstream = &http.Client{
	Transport: networkhttp.New(http.DefaultTransport.(*http.Transport)),
	// The caller's client follows redirects itself, through the relay again,
	// so every hop passes the host check.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func encodeHeader(header http.Header) string {
	data, _ := json.Marshal(header)
	return base64.StdEncoding.EncodeToString(data)
}

func decodeHeader(value string) (http.Header, error) {
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, err
	}
	header := http.Header{}
	return header, json.Unmarshal(data, &header)
}

func handleSecretRelay(w http.ResponseWriter, r *http.Request) {
	if !secretRouteAllowed(w, r) {
		return
	}
	target, err := url.Parse(r.Header.Get(relayURLHeader))
	if err != nil || (target.Scheme != "https" && target.Scheme != "http") || target.Host == "" || target.User != nil {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("invalid relay target"))
		return
	}
	header, err := decodeHeader(r.Header.Get(relayHeadersHeader))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("invalid relay headers"))
		return
	}
	keys := vault.PlaceholderKeys(target.String())
	for _, values := range header {
		for _, value := range values {
			keys = append(keys, vault.PlaceholderKeys(value)...)
		}
	}
	if len(keys) == 0 {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("the relay only carries requests that need a secret"))
		return
	}
	secrets, err := relaySecretValues(r.Context(), keys, relayHost(target))
	if err != nil {
		writeAPIError(w, http.StatusForbidden, err)
		return
	}
	rawURL, ok := vault.ReplacePlaceholders(target.String(), secrets)
	for name, values := range header {
		for i, value := range values {
			replaced, found := vault.ReplacePlaceholders(value, secrets)
			ok = ok && found
			header[name][i] = replaced
		}
	}
	if !ok {
		writeAPIError(w, http.StatusForbidden, fmt.Errorf("a secret is missing"))
		return
	}
	upstream, err := http.NewRequestWithContext(r.Context(), r.Header.Get(relayMethodHeader), rawURL, r.Body)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err)
		return
	}
	upstream.Header = header
	upstream.ContentLength = r.ContentLength
	if r.ContentLength == 0 {
		upstream.Body = http.NoBody
	}
	// Streaming APIs send while the request body is still open.
	_ = http.NewResponseController(w).EnableFullDuplex()
	response, err := relayUpstream.Do(upstream)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err)
		return
	}
	defer response.Body.Close()
	w.Header().Set(relayResponseHeader, "ok")
	w.Header().Set(relayStatusHeader, strconv.Itoa(response.StatusCode))
	w.Header().Set(relayHeadersHeader, encodeHeader(response.Header))
	w.WriteHeader(http.StatusOK)
	controller := http.NewResponseController(w)
	buffer := make([]byte, 32<<10)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, err := w.Write(buffer[:n]); err != nil {
				return
			}
			_ = controller.Flush()
		}
		if readErr != nil {
			return
		}
	}
}

// relayHost is the form the host checks compare.
func relayHost(u *url.URL) string { return config.SecretAddress(u.String()) }

// hostRule admits the exact origin of base (any scheme it uses, so a local
// provider on http keeps working) and HTTPS hosts under the given domains.
func hostRule(base string, domains ...string) func(string) bool {
	exact := ""
	if parsed, err := url.Parse(strings.TrimSpace(base)); err == nil && parsed.Host != "" {
		exact = relayHost(parsed)
	}
	return func(target string) bool {
		if exact != "" && target == exact {
			return true
		}
		parsed, err := url.Parse(target)
		if err != nil || parsed.Scheme != "https" {
			return false
		}
		host := parsed.Hostname()
		for _, domain := range domains {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return true
			}
		}
		return false
	}
}

func providerHosts(p *config.Provider) func(string) bool {
	switch {
	case p.IsChatGPTSub() || p.EffectiveAuthKind() == config.AuthKindOAuthChatGPT:
		return hostRule(p.BaseURL, "chatgpt.com", "openai.com")
	case p.IsAnthropic() || p.EffectiveAuthKind() == config.AuthKindOAuthClaude:
		return hostRule(p.BaseURL, "anthropic.com", "claude.ai", "claude.com")
	case p.IsCursorAPI() || p.IsCursorSub() || p.EffectiveAuthKind() == config.AuthKindOAuthCursor:
		return hostRule(p.BaseURL, "cursor.sh", "cursor.com")
	}
	return hostRule(p.BaseURL)
}

func webSearchHosts(root *config.Root) func(string) bool {
	return hostRule(root.WebSearchBaseURL, "googleapis.com", "api.bing.microsoft.com", "api.search.brave.com")
}

var errRelayRefused = errors.New("the Solomon daemon refused the request")

// relayErrorFrom turns a daemon refusal into an error for the caller.
func relayErrorFrom(response *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	var body struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil && body.Error != "" {
		if body.Error == vault.ErrLocked.Error() {
			return vault.ErrLocked
		}
		return fmt.Errorf("%w: %s", errRelayRefused, body.Error)
	}
	return fmt.Errorf("%w: %s", errRelayRefused, response.Status)
}

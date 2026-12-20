package webbridge

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/config"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/webaccess"
)

const maxBody = 16 << 20

type Request struct {
	webaccess.Request
	Headers http.Header `json:"headers,omitempty"`
	Body    []byte      `json:"body,omitempty"`
	Follow  bool        `json:"follow,omitempty"`
}

type Response struct {
	URL     string      `json:"url"`
	Status  int         `json:"status"`
	Headers http.Header `json:"headers"`
	Body    []byte      `json:"body"`
	Error   string      `json:"error,omitempty"`
}

func openResponse(ctx context.Context, input Request, timeout time.Duration) (*http.Response, error) {
	if !webaccess.Managed(ctx) {
		return nil, fmt.Errorf("no active Web permission policy")
	}
	cfg, err := config.LoadOptional()
	if err != nil {
		return nil, err
	}
	blocked := config.EffectiveWebFetchBlockedDomains(cfg)
	check := func(req *http.Request, via []*http.Request) error {
		if len(via) >= config.EffectiveWebFetchMaxRedirects(cfg) {
			return fmt.Errorf("HTTP redirect limit reached")
		}
		if denied, rule := webaccess.DomainBlocked(req.URL.Hostname(), blocked); denied {
			return fmt.Errorf("domain blocked (%s): %s", rule, req.URL.Host)
		}
		approval := webaccess.ForRequest(req, via)
		if len(via) == 0 {
			approval.Redirects = input.Redirects
		}
		return webaccess.Check(ctx, approval)
	}
	request, err := http.NewRequestWithContext(ctx, input.Method, input.URL, bytes.NewReader(input.Body))
	if err != nil {
		return nil, err
	}
	request = webaccess.TrackRedirects(request)
	request.Header = cleanHeaders(input.Headers)
	if err := check(request, nil); err != nil {
		return nil, err
	}
	transport := *networkhttp.DefaultClient
	transport.Timeout = 0
	if timeout > 0 {
		transport.Transport = webaccess.RequestTimeout(transport.Transport, timeout)
	}
	transport.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !input.Follow {
			return http.ErrUseLastResponse
		}
		return check(req, via)
	}
	return transport.Do(request)
}

func execute(ctx context.Context, input Request) (Response, error) {
	response, err := openResponse(ctx, input, 2*time.Minute)
	if err != nil {
		return Response{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return Response{}, err
	}
	if len(body) > maxBody {
		return Response{}, fmt.Errorf("Web response exceeds %d bytes", maxBody)
	}
	headers := cleanHeaders(response.Header)
	if response.Uncompressed {
		headers.Del("Content-Encoding")
	}
	headers.Del("Content-Length")
	return Response{URL: response.Request.URL.String(), Status: response.StatusCode, Headers: headers, Body: body}, nil
}

func cleanHeaders(source http.Header) http.Header {
	result := source.Clone()
	if result == nil {
		return make(http.Header)
	}
	for _, value := range result.Values("Connection") {
		for _, name := range strings.Split(value, ",") {
			result.Del(strings.TrimSpace(name))
		}
	}
	for _, name := range []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "TE", "Trailer", "Transfer-Encoding", "Upgrade", "Host"} {
		result.Del(name)
	}
	return result
}

func handler(lifetime context.Context, policy func() context.Context, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/websocket":
			bridgeWebSocket(lifetime, policy(), w, r)
			return
		case r.Method == http.MethodPost && (r.URL.Path == "/request" || r.URL.Path == "/download"):
		default:
			w.WriteHeader(http.StatusForbidden)
			return
		}
		ctx := policy()
		if ctx == nil || ctx.Err() != nil {
			_ = json.NewEncoder(w).Encode(Response{Error: "no active Web permission policy"})
			return
		}
		var input Request
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*maxBody)).Decode(&input)
		var result Response
		if err == nil {
			requestCtx, cancel := context.WithCancel(ctx)
			stop := context.AfterFunc(r.Context(), cancel)
			defer stop()
			defer cancel()
			if r.URL.Path == "/download" {
				streamDownload(requestCtx, w, input)
				return
			}
			result, err = execute(requestCtx, input)
		}
		if err != nil {
			result = Response{Error: err.Error()}
		}
		_ = json.NewEncoder(w).Encode(result)
	})
}

func validateURL(raw string) error {
	target, err := url.Parse(raw)
	if err != nil || target.Hostname() == "" || target.User != nil || (target.Scheme != "http" && target.Scheme != "https") {
		return fmt.Errorf("a valid HTTP(S) URL is required")
	}
	return nil
}

func streamDownload(ctx context.Context, w http.ResponseWriter, input Request) {
	if input.Method != http.MethodGet || len(input.Body) != 0 {
		http.Error(w, "download requires GET without a request body", http.StatusBadRequest)
		return
	}
	response, err := openResponse(ctx, input, 0)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		http.Error(w, fmt.Sprintf("upstream returned HTTP %d", response.StatusCode), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if response.ContentLength >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, response.Body); err != nil {
		panic(http.ErrAbortHandler)
	}
}

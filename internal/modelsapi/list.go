package modelsapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/logging"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/modelreasoning"
	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/networkhttp"
)

type ListEntry struct {
	ID string `json:"id"`
}

type listResp struct {
	Data []ListEntry `json:"data"`
}

type ListOpts struct {
	Context          context.Context
	ChatGPTAccountID string
	UserAgent        string
	AllModels        bool
}

func List(baseURL, bearer string) ([]string, error) {
	return ListWithOpts(baseURL, bearer, ListOpts{})
}

func ListForProvider(baseURL, bearer string, apiProtocol string) ([]string, error) {
	if strings.TrimSpace(apiProtocol) == "anthropic" {
		return ListAnthropic(baseURL, bearer, false)
	}
	return List(baseURL, bearer)
}

func ListWithOpts(baseURL, bearer string, opts ListOpts) (out []string, err error) {
	level := logging.WARNING_LOG_LEVEL
	defer func() {
		if err != nil {
			logging.Log(level, "models API list failed", logging.LogOptions{Params: map[string]any{"base_url": baseURL, "err": err.Error()}})
		}
	}()
	u := strings.TrimSuffix(baseURL, "/") + "/models"
	if opts.AllModels {
		u += "?all=1"
	}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	if s := strings.TrimSpace(opts.UserAgent); s != "" {
		req.Header.Set("User-Agent", s)
	}
	if s := strings.TrimSpace(opts.ChatGPTAccountID); s != "" {
		req.Header.Set("ChatGPT-Account-Id", s)
	}
	cli := &http.Client{Transport: networkhttp.NewDefaultTransport(), Timeout: 60 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		host := req.URL.Hostname()
		if opts.AllModels && isConnectionRefused(err) &&
			(strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()) {
			level = logging.DEBUG_LOG_LEVEL
		}
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("models API: %s: %s", resp.Status, string(b))
	}
	modelreasoning.CaptureList(baseURL, b)
	var lr listResp
	if err := json.Unmarshal(b, &lr); err != nil {
		return nil, err
	}
	for _, e := range lr.Data {
		if e.ID != "" {
			out = append(out, e.ID)
		}
	}
	return out, nil
}

func isConnectionRefused(err error) bool {
	const wsaConnectionRefused = syscall.Errno(10061) // WSAECONNREFUSED
	return errors.Is(err, syscall.ECONNREFUSED) ||
		(runtime.GOOS == "windows" && errors.Is(err, wsaConnectionRefused))
}
